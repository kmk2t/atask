// Package item implements the operations on items: adding, editing, closing,
// commenting, the `post` presets and keep-open, with the policy check that
// decides whether the acting role may do them.
package item

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

// TimeLayout is local time in ISO 8601 with the UTC offset.
const TimeLayout = "2006-01-02T15:04:05-07:00"

// Service performs item operations as one actor.
type Service struct {
	Store  *store.Store
	Config config.Config
	Actor  string           // role of whoever is acting
	Thread string           // thread of whoever is acting, if known (kept out of reports)
	Now    func() time.Time // clock (tests pass a fixed one)

	// BeforeWrite, when set, is called before each write that the policy
	// allows, with the time of the write (the daily copy of the database).
	BeforeWrite func(now time.Time)
}

// Closed reports whether a status is a final one.
func Closed(status string) bool {
	return status == config.StatusDone || status == config.StatusCancelled
}

// write checks the policy and runs fn in one write transaction.
func (s *Service) write(ctx context.Context, op string, fn func(tx *store.Tx, at string) error) error {
	if err := Check(s.Config, s.Actor, op); err != nil {
		return err
	}
	now := s.Now()
	if s.BeforeWrite != nil {
		s.BeforeWrite(now)
	}
	return s.Store.Write(ctx, func(tx *store.Tx) error { return fn(tx, now.Format(TimeLayout)) })
}

// AddInput describes a new item. An empty Status means open.
type AddInput struct {
	Title    string
	Body     string
	Status   string
	Assignee string
	Priority int
	Labels   []string
	Thread   string
	Due      string // yyyy-MM-dd, or ""
	Links    []store.Link
}

// Add creates an item and returns its number.
func (s *Service) Add(ctx context.Context, in AddInput) (int64, error) {
	return s.create(ctx, config.OpAdd, in)
}

// Post creates an item from the preset `name` in the given thread: the
// preset's status and assignee, labelled with the name.
func (s *Service) Post(ctx context.Context, name string, in AddInput) (int64, error) {
	p, ok := s.Config.Preset(name)
	if !ok {
		return 0, errs.New(errs.Usage, "known names: "+strings.Join(s.Config.PresetNames(), ", ")+" ([post] in config.toml)",
			"unknown post name %q", name)
	}
	if in.Thread == "" {
		return 0, errs.New(errs.Usage, "pass --thread <name>", "post needs a thread")
	}
	in.Status, in.Assignee = p.Status, p.Assignee
	in.Labels = append(append([]string{}, in.Labels...), p.Name)
	return s.create(ctx, config.OpPost, in)
}

func (s *Service) create(ctx context.Context, op string, in AddInput) (int64, error) {
	if in.Status == "" {
		in.Status = config.StatusOpen
	}
	if err := firstErr(checkTitle(in.Title), CheckStatus(s.Config, in.Status), CheckAssignee(s.Config, in.Assignee),
		checkPriority(in.Priority), checkThread(in.Thread), checkLabels(in.Labels), checkDue(in.Due)); err != nil {
		return 0, err
	}
	links, err := cleanLinks(in.Links)
	if err != nil {
		return 0, err
	}
	if err := CheckLabels(s.Config, s.Actor, in.Labels); err != nil {
		return 0, err
	}
	var id int64
	err = s.write(ctx, op, func(tx *store.Tx, at string) error {
		if err := s.checkNewLabels(tx, in.Labels); err != nil {
			return err
		}
		it := store.Item{
			Title: in.Title, Body: in.Body, Status: in.Status, Assignee: in.Assignee, Priority: in.Priority,
			Labels: AddLabels(nil, in.Labels), Thread: in.Thread, Due: in.Due, Links: changeLinks(nil, links, nil),
			CreatedAt: at, UpdatedAt: at,
		}
		if Closed(it.Status) {
			it.ClosedAt = &at
		}
		var err error
		id, err = tx.InsertItem(it)
		return err
	})
	return id, err
}

// EditInput changes fields of one item; nil fields stay as they are.
type EditInput struct {
	Title        *string
	Body         *string
	Status       *string
	Assignee     *string
	Priority     *int
	Thread       *string
	AddLabels    []string
	RemoveLabels []string
	Due          *string      // "" takes it off
	AddLinks     []store.Link // one whose URL is there already changes its name
	RemoveLinks  []string     // URLs
}

// Empty reports whether in names nothing to change.
func (in EditInput) Empty() bool {
	return in.Title == nil && in.Body == nil && in.Status == nil && in.Assignee == nil && in.Priority == nil &&
		in.Thread == nil && in.Due == nil && len(in.AddLabels) == 0 && len(in.RemoveLabels) == 0 &&
		len(in.AddLinks) == 0 && len(in.RemoveLinks) == 0
}

// onlyReview reports whether in does nothing but put the item in review.
func (in EditInput) onlyReview() bool {
	if in.Status == nil || *in.Status != config.StatusReview {
		return false
	}
	in.Status = nil
	return in.Empty()
}

// Edit changes one item. It reports false when nothing differed (nothing is
// written then). Closing or reopening through the status also needs the
// done / cancel / reopen permission.
func (s *Service) Edit(ctx context.Context, id int64, in EditInput) (bool, error) {
	var checks []error
	if in.Title != nil {
		checks = append(checks, checkTitle(*in.Title))
	}
	if in.Status != nil {
		checks = append(checks, CheckStatus(s.Config, *in.Status))
	}
	if in.Assignee != nil {
		checks = append(checks, CheckAssignee(s.Config, *in.Assignee))
	}
	if in.Priority != nil {
		checks = append(checks, checkPriority(*in.Priority))
	}
	if in.Thread != nil {
		checks = append(checks, checkThread(*in.Thread))
	}
	if in.Due != nil {
		checks = append(checks, checkDue(*in.Due))
	}
	checks = append(checks, checkLabels(in.AddLabels))
	if err := firstErr(checks...); err != nil {
		return false, err
	}
	addLinks, err := cleanLinks(in.AddLinks)
	if err != nil {
		return false, err
	}
	if err := CheckLabels(s.Config, s.Actor, append(append([]string{}, in.AddLabels...), in.RemoveLabels...)); err != nil {
		return false, err
	}
	changed := false
	err = s.write(ctx, config.OpEdit, func(tx *store.Tx, at string) error {
		before, err := tx.Item(id)
		if err != nil {
			return notFound(err, id)
		}
		if err := CheckItem(s.Config, s.Actor, config.OpEdit, before, in.onlyReview()); err != nil {
			return err
		}
		var adding []string
		for _, l := range in.AddLabels {
			if !before.HasLabel(l) && !contains(in.RemoveLabels, l) {
				adding = append(adding, l)
			}
		}
		if err := s.checkNewLabels(tx, adding); err != nil {
			return err
		}
		it := before
		setStr(&it.Title, in.Title)
		setStr(&it.Body, in.Body)
		setStr(&it.Assignee, in.Assignee)
		setStr(&it.Thread, in.Thread)
		setStr(&it.Due, in.Due)
		it.Links = changeLinks(it.Links, addLinks, in.RemoveLinks)
		if in.Priority != nil {
			it.Priority = *in.Priority
		}
		it.Labels = RemoveLabels(AddLabels(it.Labels, in.AddLabels), in.RemoveLabels)
		if in.Status != nil && *in.Status != it.Status {
			op := ""
			switch {
			case *in.Status == config.StatusDone:
				op = config.OpDone
			case *in.Status == config.StatusCancelled:
				op = config.OpCancel
			case Closed(it.Status):
				op = config.OpReopen
			}
			if op != "" {
				if err := Check(s.Config, s.Actor, op); err != nil {
					return err
				}
			}
			setStatus(&it, *in.Status, at)
		}
		if reflect.DeepEqual(before, it) {
			return nil
		}
		changed = true
		it.UpdatedAt = at
		return tx.UpdateItem(it)
	})
	return changed, err
}

func (s *Service) checkNewLabels(tx *store.Tx, labels []string) error {
	if s.Config.Labels == nil || len(labels) == 0 {
		return nil
	}
	reg, err := tx.LabelNames()
	if err != nil {
		return err
	}
	return CheckNewLabels(s.Config, s.Actor, Registry(reg), labels)
}

// setStatus changes the status and keeps closed_at in step with it.
func setStatus(it *store.Item, to, at string) {
	it.Status = to
	it.ClosedAt = nil
	if Closed(to) {
		it.ClosedAt = &at
	}
}

// CloseInput closes one item as done or cancelled.
type CloseInput struct {
	Note     string // kept as a comment by the acting role
	IfActive bool   // fail (wrong state) when the item is already done or cancelled
}

// Done marks one item done. An item that is already done is left alone
// (nothing is written, the note included) and false is reported.
func (s *Service) Done(ctx context.Context, id int64, in CloseInput) (bool, error) {
	return s.close(ctx, config.OpDone, config.StatusDone, id, in)
}

// Cancel marks one item cancelled; the reason is required.
func (s *Service) Cancel(ctx context.Context, id int64, reason string) (bool, error) {
	if strings.TrimSpace(reason) == "" {
		return false, errs.New(errs.Usage, fmt.Sprintf(`say why: atask cancel %s -m "<reason>"`, Ref(id)), "cancel needs a reason")
	}
	return s.close(ctx, config.OpCancel, config.StatusCancelled, id, CloseInput{Note: reason})
}

func (s *Service) close(ctx context.Context, op, to string, id int64, in CloseInput) (bool, error) {
	changed := false
	err := s.write(ctx, op, func(tx *store.Tx, at string) error {
		it, err := tx.Item(id)
		if err != nil {
			return notFound(err, id)
		}
		if err := CheckItem(s.Config, s.Actor, op, it, false); err != nil {
			return err
		}
		if in.IfActive && Closed(it.Status) {
			return errs.New(errs.State, fmt.Sprintf("check it with: atask show %s", Ref(id)),
				"item %s is already %s", Ref(id), it.Status)
		}
		if it.Status == to {
			return nil
		}
		setStatus(&it, to, at)
		it.UpdatedAt = at
		if err := tx.UpdateItem(it); err != nil {
			return err
		}
		changed = true
		if strings.TrimSpace(in.Note) == "" {
			return nil
		}
		_, err = tx.InsertComment(store.Comment{ItemID: id, Author: s.Actor, Body: in.Note, CreatedAt: at})
		return err
	})
	return changed, err
}

// Reopen makes a done or cancelled item open again. An item that is not
// closed is left alone.
func (s *Service) Reopen(ctx context.Context, id int64) (bool, error) {
	changed := false
	err := s.write(ctx, config.OpReopen, func(tx *store.Tx, at string) error {
		it, err := tx.Item(id)
		if err != nil {
			return notFound(err, id)
		}
		if err := CheckItem(s.Config, s.Actor, config.OpReopen, it, false); err != nil {
			return err
		}
		if !Closed(it.Status) {
			return nil
		}
		setStatus(&it, config.StatusOpen, at)
		it.UpdatedAt = at
		changed = true
		return tx.UpdateItem(it)
	})
	return changed, err
}

// Comment adds a comment to an item (which also updates the item's
// updated_at) and returns the comment's ID.
func (s *Service) Comment(ctx context.Context, id int64, body string) (int64, error) {
	if strings.TrimSpace(body) == "" {
		return 0, errs.New(errs.Usage, `give the text: atask comment <n> "<text>" or --body-file <path|->`, "comment must not be empty")
	}
	var cid int64
	err := s.write(ctx, config.OpComment, func(tx *store.Tx, at string) error {
		it, err := tx.Item(id)
		if err != nil {
			return notFound(err, id)
		}
		it.UpdatedAt = at
		if err := tx.UpdateItem(it); err != nil {
			return err
		}
		cid, err = tx.InsertComment(store.Comment{ItemID: id, Author: s.Actor, Body: body, CreatedAt: at})
		return err
	})
	return cid, err
}

func keepFilter(thread string) store.Filter {
	return store.Filter{Statuses: []string{config.StatusOpen}, Labels: []string{config.KeepLabel}, Thread: &thread, ByID: true}
}

// KeepOpen records why the thread's session should stay open: an open item
// labelled "keep" whose title is the reason. An existing one is retitled.
// It returns the item's number.
func (s *Service) KeepOpen(ctx context.Context, thread, reason string) (int64, error) {
	if thread == "" {
		return 0, errs.New(errs.Usage, "pass --thread <name>", "keep-open needs a thread")
	}
	if err := firstErr(checkTitle(reason), checkThread(thread)); err != nil {
		return 0, err
	}
	var id int64
	err := s.write(ctx, config.OpKeepOpen, func(tx *store.Tx, at string) error {
		list, err := tx.List(keepFilter(thread))
		if err != nil {
			return err
		}
		if len(list) == 0 {
			id, err = tx.InsertItem(store.Item{Title: reason, Status: config.StatusOpen,
				Labels: []string{config.KeepLabel}, Thread: thread, CreatedAt: at, UpdatedAt: at})
			return err
		}
		it := list[len(list)-1]
		id = it.ID
		if it.Title == reason {
			return nil
		}
		it.Title, it.UpdatedAt = reason, at
		return tx.UpdateItem(it)
	})
	return id, err
}

// KeepOff marks the thread's keep-open items done and returns their numbers
// (none when keep-open was not set).
func (s *Service) KeepOff(ctx context.Context, thread string) ([]int64, error) {
	var ids []int64
	err := s.write(ctx, config.OpKeepOpen, func(tx *store.Tx, at string) error {
		list, err := tx.List(keepFilter(thread))
		if err != nil {
			return err
		}
		for _, it := range list {
			setStatus(&it, config.StatusDone, at)
			it.UpdatedAt = at
			if err := tx.UpdateItem(it); err != nil {
				return err
			}
			ids = append(ids, it.ID)
		}
		return nil
	})
	return ids, err
}

// KeepReason returns the thread's keep-open reason and whether one is set.
func KeepReason(ctx context.Context, st *store.Store, thread string) (string, bool, error) {
	list, err := st.List(ctx, keepFilter(thread))
	if err != nil || len(list) == 0 {
		return "", false, err
	}
	return list[len(list)-1].Title, true, nil
}

// Awaiting returns the item a thread waits on: its newest item (keep-open
// items aside) when that is waiting or in review. name is the item's preset
// label ("question" …), or its status when it has none.
func Awaiting(ctx context.Context, st *store.Store, cfg config.Config, thread string) (it store.Item, name string, ok bool, err error) {
	it, err = st.LastItem(ctx, thread, config.KeepLabel)
	if errors.Is(err, store.ErrNotFound) {
		return it, "", false, nil
	}
	if err != nil || (it.Status != config.StatusWaiting && it.Status != config.StatusReview) {
		return it, "", false, err
	}
	name = it.Status
	for _, p := range cfg.Post {
		if it.HasLabel(p.Name) {
			name = p.Name
			break
		}
	}
	return it, name, true, nil
}

func notFound(err error, id int64) error {
	if errors.Is(err, store.ErrNotFound) {
		return NotFound(id)
	}
	return err
}

// NotFound is the error for an item number that does not exist.
func NotFound(id int64) error {
	return errs.New(errs.NotFound, "list items with: atask ls --all", "item %s not found", Ref(id))
}

func setStr(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}

func firstErr(list ...error) error {
	for _, err := range list {
		if err != nil {
			return err
		}
	}
	return nil
}

func checkTitle(t string) error {
	if strings.TrimSpace(t) == "" {
		return errs.New(errs.Usage, "give a one-line title in quotes", "title must not be empty")
	}
	if strings.ContainsAny(t, "\r\n") {
		return errs.New(errs.Usage, "put longer text in the description (-b or --body-file)", "title must be a single line")
	}
	return nil
}

func CheckStatus(cfg config.Config, s string) error {
	if cfg.HasStatus(s) {
		return nil
	}
	return errs.New(errs.Usage, "statuses: "+strings.Join(cfg.StatusNames(), ", ")+" (see: atask statuses)", "unknown status %q", s)
}

func CheckStatusName(cfg config.Config, s string) (known bool, err error) {
	if err := config.CheckLabel(s); err != nil {
		return false, errs.New(errs.Usage, "statuses: "+strings.Join(cfg.StatusNames(), ", ")+" (see: atask statuses)",
			"invalid status %q: one word without commas, not starting with -, + or @", s)
	}
	return cfg.HasStatus(s), nil
}

func checkAssigneeText(a string) error {
	if strings.ContainsAny(a, "\t\r\n") {
		return errs.New(errs.Usage, "use a short name", "assignee must be a single line without tabs")
	}
	return nil
}

func checkPriority(p int) error {
	if p < 0 {
		return errs.New(errs.Usage, "use 1 or more (the smaller, the higher); 0 removes it", "priority must not be negative")
	}
	return nil
}

func checkThread(name string) error {
	if name != "" && (strings.TrimSpace(name) == "" || strings.ContainsAny(name, "\t\r\n")) {
		return errs.New(errs.Usage, "use a short name without tabs or newlines", "invalid thread name %q", name)
	}
	return nil
}

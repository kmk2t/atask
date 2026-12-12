package item

import (
	"context"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/outbound"
	"github.com/kmk2t/atask/internal/store"
)

// Report adds text to the end of an item's report, or with replace puts text
// in its place (empty text clears it). It updates the item's updated_at and
// works on closed items too. A guarded role may add to an item with a guard
// label but not replace its report.
func (s *Service) Report(ctx context.Context, id int64, text string, replace bool) error {
	text = strings.TrimRight(text, " \t\r\n")
	if !replace && strings.TrimSpace(text) == "" {
		return errs.New(errs.Usage, `give the text: atask report <n> "<text>" or --body-file <path|->`, "report text must not be empty")
	}
	return s.write(ctx, config.OpReport, func(tx *store.Tx, at string) error {
		it, err := tx.Item(id)
		if err != nil {
			return notFound(err, id)
		}
		before := it.Report
		if replace {
			if err := checkReplace(s.Config, s.Actor, it); err != nil {
				return err
			}
			it.Report = text
		} else {
			it.Report = joinReport(it.Report, text)
		}
		if err := checkOutbound(s.Config, it, s.Thread, text, before, replace); err != nil {
			return err
		}
		it.UpdatedAt = at
		return tx.UpdateItem(it)
	})
}

// joinReport puts text after the report, with one empty line between.
func joinReport(report, text string) string {
	report = strings.TrimRight(report, " \t\r\n")
	if report == "" {
		return text
	}
	return report + "\n\n" + text
}

// checkOutbound refuses a report that could not go outside as it is: the
// whole report after the write is checked with the rules of the outbound
// guard (item numbers, #N, the item's and the writer's thread, the report
// labels, [outbound] words and patterns, the always-words file).
func checkOutbound(cfg config.Config, it store.Item, writer, text, before string, replace bool) error {
	rules := outbound.New(cfg, it.Thread, writer)
	hits := rules.Find(it.Report)
	if len(hits) == 0 {
		return nil
	}
	hint := "keep what only this workspace knows in a comment (atask comment) or the description"
	if !replace {
		// Name what the new text carries; when it carries nothing, the old
		// report does (the rules changed after it was written).
		if hits = rules.Find(text); len(hits) == 0 {
			hits = rules.Find(before)
			hint = "the report already holds this; rewrite it with atask report " + Ref(it.ID) + " --replace --body-file -"
		}
	}
	return errs.New(errs.Usage, hint,
		"the report of item %s would carry local work information, so it could not go outside as it is; nothing was written. Rewrite it and run again (do not work around this check):\n%s",
		Ref(it.ID), outbound.Describe(hits))
}

// checkReplace keeps a guarded role from replacing the report of an item
// with a guard label (it would erase what others wrote).
func checkReplace(cfg config.Config, role string, it store.Item) error {
	if !Guarded(cfg, role) {
		return nil
	}
	g, ok := guardLabel(cfg, it.Labels)
	if !ok {
		return nil
	}
	return errs.New(errs.Policy, guardHint(cfg, role, "add to the report instead: atask report "+Ref(it.ID)+` "<text>"`),
		"role %q may not replace the report of item %s: it has the label %q (policy.guard_labels)", role, Ref(it.ID), g)
}

const token = document.querySelector('meta[name="atask-token"]').content;

export async function api(path, body) {
  const opt = body === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Atask-Token': token },
    body: JSON.stringify(body),
  };
  const res = await fetch(path, opt);
  const data = await res.json().catch(() => ({ error: `${res.status} ${res.statusText}` }));
  if (!res.ok) {
    const err = new Error(data.error || res.statusText);
    err.hint = data.hint;
    throw err;
  }
  return data;
}

export function errorText(e) {
  return e.message + (!e.hint ? '' : e.hint.includes('\n') ? `\n${e.hint}` : ` (${e.hint})`);
}

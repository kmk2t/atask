import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

export function isAllowed(expression, allowed) {
  const tokens = expression.match(/\(|\)|[^\s()]+/g) ?? [];
  let at = 0;
  const atom = () => {
    const token = tokens[at++];
    if (token === "(") {
      const value = or();
      if (tokens[at++] !== ")") throw new Error("no )");
      return value;
    }
    if (token === undefined || token === ")" || token === "AND" || token === "OR" || token === "WITH") {
      throw new Error(`unexpected ${token}`);
    }
    if (tokens[at] === "WITH") {
      at += 1;
      const exception = tokens[at++];
      if (exception === undefined || ["(", ")", "AND", "OR", "WITH"].includes(exception)) {
        throw new Error("no exception after WITH");
      }
      return allowed.has(`${token} WITH ${exception}`);
    }
    return allowed.has(token);
  };
  const and = () => {
    let value = atom();
    while (tokens[at] === "AND") {
      at += 1;
      value = atom() && value;
    }
    return value;
  };
  const or = () => {
    let value = and();
    while (tokens[at] === "OR") {
      at += 1;
      value = and() || value;
    }
    return value;
  };
  try {
    const value = or();
    return at === tokens.length && value;
  } catch {
    return false;
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const allowlistPath = new URL("../license-allowlist.json", import.meta.url);
  const { allow, exceptions = [] } = JSON.parse(readFileSync(allowlistPath, "utf-8"));

  for (const exception of exceptions) {
    if (!exception.name || !exception.license || !exception.reason) {
      console.error("exceptions in license-allowlist.json need name, license, and reason");
      process.exit(1);
    }
  }

  const allowed = new Set(allow);
  const ownModule = "github.com/kmk2t/atask";

  function isException(name, license) {
    return exceptions.some((e) => e.name === name && e.license === license);
  }

  const result = spawnSync(
    "go",
    ["run", "github.com/google/go-licenses@v1.6.0", "csv", "./cmd/..."],
    { encoding: "utf-8", maxBuffer: 64 * 1024 * 1024 },
  );
  if (result.status !== 0) {
    console.error(result.stderr);
    console.error("go-licenses failed to run");
    process.exit(1);
  }

  const violations = [];
  let total = 0;
  for (const line of result.stdout.split("\n")) {
    if (!line.trim()) continue;
    const [name, , license] = line.split(",");
    if (name === ownModule) continue;
    total += 1;
    if (!isAllowed(license, allowed) && !isException(name, license)) {
      violations.push(`${name}: ${license}`);
    }
  }

  if (violations.length > 0) {
    console.error("Found licenses outside the allowlist:\n");
    for (const line of violations) console.error(`  - ${line}`);
    console.error(`\nAllowed: ${allow.join(", ")}`);
    console.error(
      "To add an exception, put name, license, and reason in exceptions in license-allowlist.json",
    );
    process.exit(1);
  }

  console.log(`All ${total} dependency modules have licenses on the allowlist`);
}

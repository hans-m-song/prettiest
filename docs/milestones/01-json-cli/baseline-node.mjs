import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { performance } from "node:perf_hooks";

const prettier = await import(pathToFileURL(process.argv[2]).href);
const directory = process.argv[3];
const fixtures = JSON.parse(readFileSync(join(directory, "fixtures.json"), "utf8"));
const results = [];
for (const fixture of fixtures) {
  const source = readFileSync(join(directory, `${fixture.name}.json`), "utf8");
  // Warm the same API/process before timed samples. No explicit GC is forced.
  for (let i = 0; i < 5; i++) await prettier.format(source, { parser: "json" });
  const samples = [];
  for (let sample = 0; sample < 3; sample++) {
    const start = performance.now();
    for (let i = 0; i < 20; i++) {
      await prettier.format(source, { parser: "json" });
    }
    samples.push((performance.now() - start) / 20);
  }
  results.push({ name: fixture.name, ms_per_op: samples });
}
process.stdout.write(JSON.stringify(results));

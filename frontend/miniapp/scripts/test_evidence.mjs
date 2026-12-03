// Node also emits a successful file wrapper when a file registers no matching tests.
// Only results reported from inside the isolated test file carry entryFile.
export default async function* testEvidence(events) {
  let passed = 0;
  for await (const { type, data } of events) {
    if (
      type === "test:pass" &&
      data.entryFile &&
      data.details.type === "test" &&
      data.skip === undefined &&
      data.todo === undefined
    ) {
      passed++;
    }
  }
  yield `MINI App executed passing tests: ${passed}\n`;
  if (passed === 0) {
    process.exitCode = 1;
    yield "No MINI App test case passed execution.\n";
  }
}

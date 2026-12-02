import assert from "node:assert/strict";
import { test } from "node:test";
import React, { act } from "react";
import { PDFTextExtraction } from "../src/business/pdf-text-extraction/PDFTextExtraction";
import { fixture, flush } from "./workflow_fixture";

for (const pending of [false, true]) {
  test(`PDF extraction clears ${pending ? "an in-flight result" : "completed private text"} on logout`, async () => {
    let sendResult: (response: Response) => void = () => {};
    const f = await fixture(<PDFTextExtraction />, "", async (request, next) => {
      if (!request.url.endsWith("/tools/poppler/extractions")) return next(request);
      const body = await request.clone().json();
      assert.deepEqual(body, { filename: "sample.pdf", data: "JVBERi0=" });
      if (!pending) return Response.json({ text: "private extraction" });
      return new Promise((resolve) => {
        sendResult = resolve;
      });
    });
    try {
      await act(async () => {
        const input = f.node<HTMLInputElement>("pdf-text-extraction-file");
        Object.defineProperty(input, "files", {
          value: [new window.File(["%PDF-"], "sample.pdf")],
        });
        input.dispatchEvent(new Event("change", { bubbles: true }));
        await flush();
        input.form!.requestSubmit();
        await flush();
      });
      const requests = f.requests.filter((request) =>
        request.url.endsWith("/tools/poppler/extractions"),
      );
      assert.equal(requests.length, 1);
      assert.equal(requests[0].headers.get("X-CSRF-Token"), "c".repeat(43));
      if (!pending)
        assert.equal(
          f.node<HTMLTextAreaElement>("pdf-text-extraction-output").value,
          "private extraction",
        );
      await f.click("logout");
      if (pending) {
        await act(async () => {
          sendResult(Response.json({ text: "late private extraction" }));
          await flush();
        });
      }
      assert.equal(document.getElementById("pdf-text-extraction-output"), null);
      assert.equal(f.node<HTMLInputElement>("pdf-text-extraction-file").files?.length, 0);
      assert.equal(
        f.node<HTMLInputElement>("pdf-text-extraction-file").form!.querySelector("button")!
          .disabled,
        true,
      );
    } finally {
      await f.dispose();
    }
  });
}

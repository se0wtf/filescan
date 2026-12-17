import { test, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Retention } from "./retention";

test("locked retention identifies its override and disables editing", () => {
  const html = renderToStaticMarkup(
    <Retention
      setting={{ source: "environment", value: 17, locked: true }}
      saved={() => {}}
    />,
  );
  expect(html).toContain("environment");
  expect(html).toContain("17");
  expect(html).toContain("disabled");
});

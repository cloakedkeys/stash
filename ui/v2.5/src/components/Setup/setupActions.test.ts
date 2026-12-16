import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const setup = readFileSync(new URL("./Setup.tsx", import.meta.url), "utf8");
const styles = readFileSync(new URL("./styles.scss", import.meta.url), "utf8");

it("keeps the final setup actions in a wrapping row with room between buttons", () => {
  const confirm = setup.slice(setup.indexOf("const ConfirmStep:"));
  expect(confirm).toMatch(
    /className="setup-actions">.*?id="actions.previous_action".*?id="actions.confirm"/s
  );
  expect(styles).toMatch(/\.setup-actions \{[^}]*flex-wrap: wrap;/);
  expect(styles).toMatch(/\.setup-actions \{[^}]*gap: 1rem;/);
});

it("allows long labels and directory paths to fit on phones", () => {
  expect(setup).not.toContain("mx-2 p-5");
  const button = styles.match(/\.setup-actions \{[^}]*> \.btn \{([^}]*)/)?.[1];
  expect(button).toContain("max-width: 100%;");
  expect(button).toContain("overflow-wrap: anywhere;");
  expect(button).toContain("padding: 1rem;");
});

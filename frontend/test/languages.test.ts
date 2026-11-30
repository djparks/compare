import { describe, expect, it } from "vitest";
import { languageFor } from "../src/lib/languages";

describe("languageFor", () => {
  it("picks a mode by extension or name", () => {
    expect(languageFor("/x/main.go")).toBe("go");
    expect(languageFor("C:\\src\\App.TSX")).toBe("typescript");
    expect(languageFor("/x/Dockerfile")).toBe("dockerfile");
    expect(languageFor("/x/Dockerfile.dev")).toBe("dockerfile");
    expect(languageFor("/x/Makefile")).toBe("shell");
    expect(languageFor("/x/.gitignore")).toBe("properties");
    expect(languageFor("/x/data.json")).toBe("json");
  });
  it("gives plain text for unknown or extensionless files", () => {
    expect(languageFor("/x/notes.txt")).toBeNull();
    expect(languageFor("/x/README")).toBeNull();
    expect(languageFor("")).toBeNull();
  });
});

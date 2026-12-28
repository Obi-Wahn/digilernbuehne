// Baut vor den Tests einmal das Programm aus dem aktuellen Quelltext.
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

export default function bauen() {
  const ordner = mkdtempSync(join(tmpdir(), "dlb-programm-"));
  const programm = join(ordner, process.platform === "win32" ? "digilernbuehne.exe" : "digilernbuehne");
  execFileSync("go", ["build", "-o", programm, "."], {
    cwd: fileURLToPath(new URL("../..", import.meta.url)),
    stdio: "inherit",
  });
  process.env.DLB_PROGRAMM = programm;
  return () => rmSync(ordner, { recursive: true, force: true });
}

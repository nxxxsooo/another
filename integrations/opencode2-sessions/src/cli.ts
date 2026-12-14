import { execFile } from "node:child_process"
import { promisify } from "node:util"
import { executable } from "./runtime.ts"

export type Run = (args: string[], cwd: string) => Promise<string>
const exec = promisify(execFile)
export const runAnother: Run = async (args, cwd) => (await exec(executable, args, { cwd, timeout: 30_000, maxBuffer: 16 << 20, windowsHide: true })).stdout

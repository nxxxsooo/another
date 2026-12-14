import { defineConfig } from "vite"
import { gui } from "@opencode/plugin/gui/vite"

// dist/gui-experimental.cjs is committed and embedded in the Go binary; CI
// rebuilds it and fails on any difference.
export default defineConfig({ plugins: [gui()] })

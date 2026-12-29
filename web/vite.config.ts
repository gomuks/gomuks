import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"
import svgr from "vite-plugin-svgr"
import elementCallPlugin from "./vite-element-call.ts"

const splitDeps = ["katex", "leaflet", "monaco-editor", "matrix-widget-api", "@dnd-kit"]

export default defineConfig({
	base: "./",
	build: {
		target: ["esnext", "firefox153", "chrome155", "safari27"],
		chunkSizeWarningLimit: 4500,
		rollupOptions: {
			output: {
				manualChunks: id => {
					if (
						id === "\0vite/preload-helper.js"
						|| (id.includes("node_modules") && !splitDeps.some(dep => id.includes(dep)))
					) {
						return "vendor"
					} else if (id.endsWith("/emoji/data.json")) {
						return "emoji"
					}
				},
			},
		},
	},
	plugins: [
		react(),
		svgr({
			svgrOptions: {
				replaceAttrValues: {
					"#5f6368": "currentColor",
				},
			},
		}),
		elementCallPlugin,
	],
	resolve: {
		alias: {
			"@": "/src",
		},
	},
	server: {
		allowedHosts: true,
		proxy: {
			"/_gomuks/websocket": {
				target: "http://localhost:29325",
				ws: true,
			},
			"/_gomuks": {
				target: "http://localhost:29325",
			},
		},
	},
})

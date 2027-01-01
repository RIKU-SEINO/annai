import preact from "@preact/preset-vite";
import { defineConfig } from "wxt";
import { apiBaseUrl, hostPermission } from "#/config.ts";

export default defineConfig({
  manifest: () => ({
    name: "annai",
    description: "初めて使うWebサイトでも目的を達成できるように、画面の上で手伝う",
    permissions: ["activeTab", "scripting", "storage"],
    host_permissions: [hostPermission(apiBaseUrl(import.meta.env.WXT_API_BASE_URL))],
    optional_host_permissions: ["https://*/*", "http://*/*"],
    action: { default_title: "annai" },
  }),
  dev: {
    server: { host: "0.0.0.0", port: 3000 },
  },
  vite: () => ({
    plugins: [preact()],
  }),
});

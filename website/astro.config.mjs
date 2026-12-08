import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";

// The site is served from the root of its host unless BASE_PATH names a folder, as a project page of GitHub Pages has.
export default defineConfig({
  site: process.env.SITE_URL,
  base: process.env.BASE_PATH,
  // The pages of the documents link to one another by relative paths, which hold only under an address that ends in a slash.
  trailingSlash: "always",
  integrations: [
    starlight({
      title: "PixelRow",
      description: "How to use PixelRow, a desktop database client with a space for every project.",
      logo: { src: "./public/icon.svg" },
      favicon: "/icon.svg",
      social: [{ icon: "github", label: "GitHub", href: "https://github.com/v420v/pixelrow" }],
      customCss: ["./src/styles/docs.css"],
      sidebar: [
        {
          label: "Start here",
          items: [
            { label: "Introduction", slug: "docs" },
            { label: "Getting started", slug: "docs/getting-started" },
          ],
        },
        {
          label: "Using the app",
          items: [
            { label: "Spaces", slug: "docs/spaces" },
            { label: "Connections", slug: "docs/connections" },
            { label: "Running queries", slug: "docs/queries" },
            { label: "Browsing and editing rows", slug: "docs/tables" },
            { label: "ER diagrams", slug: "docs/diagrams" },
            { label: "Exports, dumps, and SQL files", slug: "docs/files" },
            { label: "Read-only connections", slug: "docs/read-only" },
            { label: "SSH tunnels", slug: "docs/ssh-tunnels" },
          ],
        },
        {
          label: "Reference",
          items: [
            { label: "Config file", slug: "docs/config-file" },
            { label: "Databases", slug: "docs/databases" },
            { label: "Keyboard shortcuts", slug: "docs/shortcuts" },
          ],
        },
      ],
    }),
  ],
});

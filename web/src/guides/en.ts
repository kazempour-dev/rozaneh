export default import.meta.glob<string>("../../../docs/en/*.md", { query: "?raw", import: "default", eager: true });

export default import.meta.glob<string>("../../../docs/fa/*.md", { query: "?raw", import: "default", eager: true });

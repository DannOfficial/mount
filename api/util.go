package mountapi

// mountPrefix is the unique prefix the edge rewrite uses to route
// application URLs into this function (see vercel.json).
const mountPrefix = "/api/app/__mount"

// apiVersion helps confirm the deployed function binary is fresh.
const apiVersion = "2026-12-01.1"

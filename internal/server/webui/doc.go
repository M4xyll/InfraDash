// Package webui serves the single-page application embedded in the server
// binary. The SPA build (web/dist) is copied into ./dist before compiling the
// server (make web); without it, a placeholder page (./placeholder) explains
// how to build the UI, so the server always builds and starts.
//
// Serving rules:
//   - existing files are served with an explicit Content-Type and an ETag;
//     hashed build output under /static/ (Vite build.assetsDir) is cached
//     forever (immutable), everything else revalidates (index.html: no-cache);
//   - GET/HEAD paths without a file extension that match no file are client
//     routes and receive index.html (SPA fallback), /assets/<uuid> included;
//   - missing paths with an extension, anything missing under /static/,
//     hidden files, directories and anything under /api/ answer 404;
//     directories are never listed.
package webui

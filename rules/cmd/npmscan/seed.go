package main

// seedPackages is a broad set of widely-used npm packages. The scanner fetches
// live weekly-download counts for each and keeps the top N, so the final
// selection is ranked by real popularity rather than this list's order. The
// set deliberately spans Node utilities, web frameworks, build tooling, and
// browser/DOM libraries (the last most likely to contain real DOM sinks).
var seedPackages = []string{
	// Core utilities
	"lodash", "underscore", "ramda", "immutable", "rxjs", "async", "bluebird",
	"chalk", "kleur", "picocolors", "colors", "ansi-styles", "supports-color",
	"color-convert", "debug", "ms", "commander", "yargs", "minimist", "meow",
	"semver", "uuid", "nanoid", "tslib", "classnames", "prop-types",
	"date-fns", "dayjs", "moment", "luxon",
	// FS / streams / shell
	"glob", "fast-glob", "globby", "chokidar", "fs-extra", "graceful-fs",
	"rimraf", "mkdirp", "cross-spawn", "execa", "shelljs", "readable-stream",
	"through2", "pump", "once", "end-of-stream",
	// HTTP / network / server
	"axios", "node-fetch", "got", "request", "express", "koa", "body-parser",
	"qs", "cookie", "accepts", "send", "serve-static", "cors", "ws",
	"mime", "mime-types", "content-type", "finalhandler", "raw-body",
	"http-errors", "iconv-lite", "form-data", "follow-redirects",
	// Parsing / templating / markup (likely DOM sinks)
	"marked", "markdown-it", "handlebars", "ejs", "pug", "mustache",
	"cheerio", "jsdom", "dompurify", "sanitize-html", "he", "entities",
	"parse5", "htmlparser2", "css-select", "domhandler", "domutils",
	// Frontend frameworks / view
	"react", "react-dom", "vue", "svelte", "preact", "jquery",
	"redux", "react-redux", "styled-components", "@emotion/react",
	"d3", "three", "chart.js", "echarts", "@popperjs/core",
	// Build tools / compilers
	"typescript", "@babel/core", "@babel/runtime", "esbuild", "rollup",
	"webpack", "vite", "postcss", "autoprefixer", "sass", "terser",
	"@babel/parser", "acorn", "espree", "magic-string", "source-map",
	// Lint / test / format
	"eslint", "prettier", "jest", "mocha", "chai", "sinon", "vitest",
	"@typescript-eslint/parser", "yaml", "js-yaml", "ajv", "zod",
	// Misc heavy hitters
	"core-js", "regenerator-runtime", "object-assign", "inherits",
	"safe-buffer", "util-deprecate", "wrappy", "isarray", "string_decoder",
	"@types/node", "dotenv", "ignore", "micromatch", "picomatch",
	"node-html-parser", "highlight.js", "prismjs", "katex", "codemirror",
}

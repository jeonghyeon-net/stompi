// What the code of the app may use: a new library has to be added here.
module.exports = {
  forbidden: [
    {
      name: "known-libraries",
      severity: "error",
      from: { path: "^src" },
      to: {
        dependencyTypes: ["npm"],
        pathNot: "node_modules/(solid-js|@connectrpc/connect|@connectrpc/connect-web|@bufbuild/protobuf)/",
      },
    },
    { name: "no-dev-libraries", severity: "error", from: { path: "^src" }, to: { dependencyTypes: ["npm-dev"] } },
    { name: "gen-is-generated", severity: "error", from: { path: "^src/gen" }, to: { path: "^src/(?!gen/)" } },
    { name: "no-cycles", severity: "error", from: {}, to: { circular: true } },
    { name: "resolvable", severity: "error", from: {}, to: { couldNotResolve: true } },
  ],
  options: {
    doNotFollow: { path: "node_modules" },
    tsPreCompilationDeps: true,
    tsConfig: { fileName: "tsconfig.json" },
    enhancedResolveOptions: { exportsFields: ["exports"], conditionNames: ["import", "types", "default"] },
  },
};

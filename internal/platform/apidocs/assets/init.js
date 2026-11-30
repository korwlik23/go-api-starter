// Starts Scalar with the documents this API publishes. Served as a file, not
// inline, so the page keeps a script-src 'self' Content-Security-Policy.
(function () {
  "use strict";
  var mount = document.getElementById("docs-root");
  var sources = JSON.parse(mount.getAttribute("data-sources") || "[]");
  var shared = {
    // "Try it" calls this API on the origin serving the docs, whatever host
    // the OpenAPI document was generated with.
    servers: [{ url: window.location.origin + "/api/v1" }],
    // Nothing leaves this origin: no hosted proxy, telemetry or AI agent.
    proxyUrl: "",
    telemetry: false,
    agent: { disabled: true },
    withDefaultFonts: false,
    persistAuth: false,
    hideClientButton: true,
    showDeveloperTools: "never",
  };
  // One configuration per document, so every document gets the same settings.
  window.Scalar.createApiReference(mount, sources.map(function (source) {
    return Object.assign({}, shared, source);
  }));
})();

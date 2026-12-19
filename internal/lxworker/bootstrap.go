package lxworker

// The runtime never receives Go functions, maps, errors, or objects. Only a
// private closure exchanges primitive strings with the worker; callbacks run
// after the caller returns, so cancelling a queued request needs no network.
const bootstrap = `
(function (config) {
  "use strict";
  const parse = JSON.parse, stringify = JSON.stringify;
  const define = Object.defineProperty, freeze = Object.freeze;
  const own = Function.call.bind(Object.prototype.hasOwnProperty);
  const includes = Function.call.bind(Array.prototype.includes);
  const keys = Object.keys, array = Array.isArray;
  const resolve = Promise.resolve.bind(Promise);
  const then = Function.call.bind(Promise.prototype.then);
  const ErrorType = Error;
  function constant(target, key, value) {
    define(target, key, {value, writable: false, configurable: false});
  }
  // Disable string evaluation through both globals and intrinsic function
  // prototypes, including those used for generator and async functions.
  for (const fn of [function(){}, function*(){}, async function(){}]) {
    constant(Object.getPrototypeOf(fn), "constructor", undefined);
  }
  constant(globalThis, "eval", undefined);
  constant(globalThis, "Function", undefined);
  constant(globalThis, "window", globalThis);

  const job = parse(config);
  const queue = Object.create(null);
  let handler, manifest, started = false, failed = false;
  let end = 0, head = 0, active, result;
  function reject() { failed = true; throw new ErrorType("unsupported"); }
  function request(url, options, callback) {
    if (typeof options === "function") { callback = options; options = {}; }
    if (!started || job.Action === "init" || end >= 8 ||
        typeof url !== "string" || !url || url.length > 4096 ||
        typeof callback !== "function" || !options ||
        typeof options !== "object" || (options.method !== undefined && options.method !== "GET")) {
      return reject();
    }
    for (const key of keys(options)) if (key !== "method") return reject();
    const entry = {url, callback, cancelled: false};
    queue[end++] = entry;
    return () => { entry.cancelled = true; };
  }
  const lx = freeze({
    base: job.Origin, env: job.Env, EVENT_NAMES: freeze({request:"request", inited:"inited"}),
    on(name, fn) {
      if (started || name !== "request" || typeof fn !== "function" || handler) return reject();
      handler = fn;
    },
    send(name, payload) {
      if (started || name !== "inited" || manifest !== undefined || !payload ||
          payload.status !== true || !payload.sources) return reject();
      manifest = stringify(payload.sources);
      if (!manifest || manifest.length > 65536) return reject();
    },
    request
  });
  constant(globalThis, "lx", lx);

  function start() {
    if (failed || !handler || !manifest || started) return reject();
    const sources = parse(manifest);
    if (!sources || typeof sources !== "object" || array(sources) || !keys(sources).length) return reject();
    started = true;
    if (job.Action === "init") { result = manifest; return; }
    let id, spec;
    for (const name of keys(sources)) {
      if (job.Source && name !== job.Source) continue;
      const s = sources[name];
      if (!s || !own(s,"actions") || !array(s.actions) || !includes(s.actions,job.Action)) continue;
      if (job.Action === "musicUrl" && job.Quality &&
          (!own(s,"qualitys") || !array(s.qualitys) || !includes(s.qualitys,job.Quality))) continue;
      if (id === undefined) { id = name; spec = s; }
      if (job.Action !== "musicUrl" || includes(s.actions,"search")) {
        id = name; spec = s; break;
      }
    }
    if (!id) return reject();
    const type = job.Quality || (job.Action === "musicUrl" && own(spec,"qualitys") && array(spec.qualitys) && spec.qualitys[0]) || "";
    const value = handler({source:id, action:job.Action, info:{
      keyword:job.Keyword, type, musicInfo:{id:job.ID}
    }});
    then(resolve(value), data => {
      if (job.Action === "search" && !array(data)) return reject();
      result = stringify(data);
    }, () => { failed = true; });
  }
  return function (cmd, arg) {
    if (failed) return "!";
    if (cmd === "start") { start(); return ""; }
    if (cmd === "reply") {
      const reply = parse(arg);
      if (!active) return reject();
      const callback = active.callback;
      active = null;
      if (reply.Failed) callback(new ErrorType("request failed"));
      else {
        let body = reply.Body;
        try { body = parse(body); } catch (_) {}
        callback(null,{statusCode:reply.Status,body},body);
      }
      return "";
    }
    if (cmd !== "poll") return reject();
    if (result !== undefined) return "=" + result;
    while (head < end) {
      const next = queue[head++];
      if (!next.cancelled) { active = next; return "?" + next.url; }
    }
    return "!";
  };
})
`

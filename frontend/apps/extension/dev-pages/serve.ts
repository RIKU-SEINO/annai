import { readFile } from "node:fs/promises";
import { createServer } from "node:http";

// pages は、配る確認用のページを、パスごとに表す。
const pages: ReadonlyMap<string, string> = new Map([
  ["/", "index.html"],
  ["/address.html", "address.html"],
  ["/plan.html", "plan.html"],
  ["/done.html", "done.html"],
]);

// port は、確認用のページを配るポートを表す。compose.yaml で手元に出している 3000 番を使う。
const port = 3000;

createServer((request, response) => {
  const path = new URL(request.url ?? "/", "http://localhost").pathname;
  const file = pages.get(path);
  if (file === undefined) {
    response.writeHead(404).end();
    return;
  }
  readFile(new URL(file, import.meta.url)).then(
    (body) => response.writeHead(200, { "content-type": "text/html; charset=utf-8" }).end(body),
    () => response.writeHead(500).end(),
  );
}).listen(port, "0.0.0.0");

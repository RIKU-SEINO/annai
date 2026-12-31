// defaultApiBaseUrl は、設定がないときの annai API の URL を表す。手元の開発用のサーバーを指す。
const defaultApiBaseUrl = "http://localhost:8080";

// apiBaseUrl は、ビルドのときに渡した value から annai API の URL を返す。
export function apiBaseUrl(value: unknown): string {
  if (typeof value !== "string" || value === "") return defaultApiBaseUrl;
  return new URL(value).toString().replace(/\/$/, "");
}

// hostPermission は、annai API の URL baseUrl に送るための host_permissions のパターンを返す。
export function hostPermission(baseUrl: string): string {
  return `${new URL(baseUrl).origin}/*`;
}

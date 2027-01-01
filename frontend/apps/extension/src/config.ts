// defaultApiBaseUrl は、設定がないときに使う、ローカルの開発用の annai API の URL を表す。
const defaultApiBaseUrl = "http://localhost:8080";

// apiBaseUrl は、ビルド時に渡した value から annai API の URL を返す。
export function apiBaseUrl(value: unknown): string {
  if (typeof value !== "string" || value === "") return defaultApiBaseUrl;
  return new URL(value).toString().replace(/\/$/, "");
}

// hostPermission は、annai API の URL baseUrl にリクエストを送信するための host_permissions のパターンを返す。
export function hostPermission(baseUrl: string): string {
  return `${new URL(baseUrl).origin}/*`;
}

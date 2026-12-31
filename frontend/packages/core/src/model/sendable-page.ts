declare const sendable: unique symbol;

// RawPage は、読み取りの実装が返す、入力欄の値を除いた画面を表す。
export type RawPage = Readonly<{ url: string; title: string; format: string; content: string }>;

// SendablePage は、送ってよいと確かめた画面を表す。toSendablePage でしか作れない。
export type SendablePage = RawPage & { readonly [sendable]: true };

// passwordFieldPattern は、画面の構造に残ったパスワード欄を表す。
const passwordFieldPattern = /\btype=["']?password\b/i;

// toSendablePage は、URL のクエリとフラグメントを除き、パスワード欄が残っていないことを確かめた SendablePage を返す。
export function toSendablePage(page: RawPage): SendablePage {
  if (passwordFieldPattern.test(page.content)) {
    throw new Error("page contains a password field");
  }
  return { ...page, url: originAndPath(page.url) } as SendablePage;
}

// originAndPath は、url のオリジンとパスを返す。
function originAndPath(url: string): string {
  const parsed = new URL(url);
  return `${parsed.origin}${parsed.pathname}`;
}

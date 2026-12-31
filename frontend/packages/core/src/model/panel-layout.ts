// PanelPosition は、パネルの右下の角の位置を、表示領域の右下からの距離（px）で表す。
export type PanelPosition = Readonly<{ right: number; bottom: number }>;

// PanelSize は、パネルの幅と高さ（px）を表す。
export type PanelSize = Readonly<{ width: number; height: number }>;

// PanelFrame は、パネルを置く位置と大きさを表す。size がなければ、いまの大きさのままにする。
export type PanelFrame = Readonly<{ position: PanelPosition; size?: PanelSize }>;

// PanelLayout は、パネルの位置、大きさ、畳んでいるかを表す。
// position がなければ既定の右下に置き、size がなければ中身に合わせた大きさにする。
export type PanelLayout = Readonly<{ position?: PanelPosition; size?: PanelSize; collapsed: boolean }>;

// Viewport は、表示領域の幅と高さ（px）を表す。
export type Viewport = Readonly<{ width: number; height: number }>;

// SizeLimits は、パネルの大きさの下限と上限（px）を表す。
export type SizeLimits = Readonly<{ minWidth: number; minHeight: number; maxWidth: number; maxHeight: number }>;

// defaultLayout は、保存したものがないときのパネルの状態を表す。
export const defaultLayout: PanelLayout = { collapsed: false };

// minWidthEm と minHeightEm と maxWidthEm は、パネルの大きさの下限と幅の上限を、パネルの文字の大きさの倍数で表す。
const minWidthEm = 18;
const minHeightEm = 12;
const maxWidthEm = 40;

// viewportMarginEm は、幅の上限を決めるときに、表示領域の左右に残す幅を、文字の大きさの倍数で表す。
const viewportMarginEm = 2;

// maxHeightRatio は、高さの上限を、表示領域の高さとの比で表す。
const maxHeightRatio = 0.9;

// sizeLimits は、文字の大きさ emPx と表示領域 viewport から、パネルの大きさの下限と上限を返す。
export function sizeLimits(emPx: number, viewport: Viewport): SizeLimits {
  return {
    minWidth: minWidthEm * emPx,
    minHeight: minHeightEm * emPx,
    maxWidth: Math.min(maxWidthEm * emPx, viewport.width - viewportMarginEm * emPx),
    maxHeight: viewport.height * maxHeightRatio,
  };
}

// clampSize は、size を limits の範囲に収めた大きさを返す。
// 表示領域が狭く、上限が下限より小さいときは、表示領域に収まるよう上限を優先する。
export function clampSize(size: PanelSize, limits: SizeLimits): PanelSize {
  return {
    width: clamp(size.width, limits.minWidth, limits.maxWidth),
    height: clamp(size.height, limits.minHeight, limits.maxHeight),
  };
}

// clampPosition は、大きさ size のパネルが viewport からはみ出さないように、position を収めた位置を返す。
export function clampPosition(position: PanelPosition, size: PanelSize, viewport: Viewport): PanelPosition {
  return {
    right: clamp(position.right, 0, Math.max(0, viewport.width - size.width)),
    bottom: clamp(position.bottom, 0, Math.max(0, viewport.height - size.height)),
  };
}

// clamp は、value を min 以上 max 以下に収めた値を返す。max が min より小さいときは max を返す。
function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

// LayoutStore は、PanelLayout を保存する部品を表す。
export interface LayoutStore {
  // load は、保存した PanelLayout を返す。なければ返さない。
  load(): Promise<PanelLayout | undefined>;
  // save は、layout を保存する。
  save(layout: PanelLayout): Promise<void>;
}

// RawLayoutStore は、動かす側が用意する、検証する前の PanelLayout の保存先を表す。
export interface RawLayoutStore {
  // load は、保存した値を、形を確かめずに返す。なければ undefined を返す。
  load(): Promise<unknown>;
  // save は、layout を保存する。
  save(layout: PanelLayout): Promise<void>;
}

// LayoutController は、パネルの位置、大きさ、開閉を変えて保存する順番を表す。
export interface LayoutController {
  // getState は、いまのパネルの状態を返す。
  getState(): PanelLayout;
  // subscribe は、状態が変わるたびに listener を呼び、呼ぶのをやめる関数を返す。
  subscribe(listener: () => void): () => void;
  // restore は、保存した状態を読み込む。
  // 読み込みを待つ間に利用者が状態を変えていたら、読み込んだものは使わない。
  restore(): Promise<void>;
  // toggle は、パネルが開いていれば畳み、畳んでいれば開く。
  toggle(): void;
  // setCollapsed は、collapsed が true ならパネルを畳み、false なら開く。
  setCollapsed(collapsed: boolean): void;
  // place は、パネルを frame の位置と大きさに置く。
  place(frame: PanelFrame): void;
}

// createLayoutController は、store に保存しながらパネルの状態を変える LayoutController を生成する。
export function createLayoutController(store: LayoutStore): LayoutController {
  let state = defaultLayout;
  let changed = false;
  const listeners = new Set<() => void>();

  // setState は、状態を next にし、購読している listener に知らせる。
  const setState = (next: PanelLayout): void => {
    state = next;
    for (const listener of listeners) listener();
  };

  // update は、状態を next にして保存する。保存に失敗しても、表示は next のままにする。
  const update = (next: PanelLayout): void => {
    changed = true;
    setState(next);
    store.save(next).catch((error: unknown) => {
      console.error("annai: layout save failed", error instanceof Error ? error.name : typeof error);
    });
  };

  return {
    getState: () => state,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    restore: async () => {
      try {
        const saved = await store.load();
        if (saved !== undefined && !changed) setState(saved);
      } catch (error) {
        console.error("annai: layout load failed", error instanceof Error ? error.name : typeof error);
      }
    },
    toggle: () => update({ ...state, collapsed: !state.collapsed }),
    setCollapsed: (collapsed) => {
      if (state.collapsed !== collapsed) update({ ...state, collapsed });
    },
    place: (frame) =>
      update({ ...state, position: frame.position, ...(frame.size === undefined ? {} : { size: frame.size }) }),
  };
}

import * as v from "valibot";
import type { LayoutStore, PanelLayout, RawLayoutStore } from "#/model/panel-layout.ts";

// PixelSchema は、0 以上の有限な px の値を検証する。
const PixelSchema = v.pipe(v.number(), v.finite(), v.minValue(0));

// LayoutSchema は、保存した PanelLayout を検証する。
const LayoutSchema = v.object({
  position: v.exactOptional(v.object({ right: PixelSchema, bottom: PixelSchema })),
  size: v.exactOptional(v.object({ width: PixelSchema, height: PixelSchema })),
  collapsed: v.boolean(),
});

// parseLayout は、保存した値 value を検証した PanelLayout を返す。形式が合わなければ undefined を返す。
export function parseLayout(value: unknown): PanelLayout | undefined {
  const result = v.safeParse(LayoutSchema, value);
  return result.success ? result.output : undefined;
}

// createValidatingLayoutStore は、raw から読み込んだ値を検証し、形式が合わない値を無視する LayoutStore を生成する。
// 形式が合わない値は削除せず、次に保存するときに上書きする。
export function createValidatingLayoutStore(raw: RawLayoutStore): LayoutStore {
  return {
    load: async () => parseLayout(await raw.load()),
    save: (layout) => raw.save(layout),
  };
}

import type { Operation } from "#/model/action.ts";

// IrreversibleGuard は、annai が実行する前に、元に戻せない操作のおそれがあるかを判定するインターフェースを表す。
export interface IrreversibleGuard {
  // mayBeIrreversible は、operation が元に戻せない操作のおそれがあるかを返す。
  mayBeIrreversible(operation: Operation): boolean;
}

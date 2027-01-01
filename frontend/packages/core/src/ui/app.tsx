import { useErrorBoundary } from "preact/hooks";
import type { TargetLocator } from "#/model/page-reader.ts";
import type { LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import { ErrorFallback } from "#/ui/error-fallback.tsx";
import { RunView } from "#/ui/run-view.tsx";
import themeCss from "#/ui/theme.css?inline";

// AppProps は、App の props を表す。
export type AppProps = Readonly<{ controller: RunController; layout: LayoutController; locator: TargetLocator }>;

// App は、annai のテーマを適用した要素の中に、パネルとハイライトを返す。
// 描画中にエラーが起きた場合は、エラーの表示を返す。
export function App({ controller, layout, locator }: AppProps) {
  const [error, resetError] = useErrorBoundary((caught: unknown) => {
    console.error("annai: render error", caught instanceof Error ? caught.name : typeof caught);
  });
  return (
    <div class="annai-theme">
      <style>{themeCss}</style>
      {error === undefined ? (
        <RunView controller={controller} layout={layout} locator={locator} />
      ) : (
        <ErrorFallback onClose={resetError} />
      )}
    </div>
  );
}

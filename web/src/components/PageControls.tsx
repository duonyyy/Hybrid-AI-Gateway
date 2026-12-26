export function PageControls({
  after,
  next,
  pending,
  onPage,
  onReload,
}: {
  after: string;
  next?: string;
  pending: boolean;
  onPage: (cursor: string) => void;
  onReload: () => void;
}) {
  return (
    <div className="actions">
      <button
        type="button"
        disabled={pending}
        onClick={() => (after ? onPage("") : onReload())}
      >
        {after ? "Về trang đầu" : "Tải lại danh sách"}
      </button>
      <button
        type="button"
        disabled={!next || pending}
        onClick={() => {
          if (next) onPage(next);
        }}
      >
        Trang tiếp
      </button>
    </div>
  );
}

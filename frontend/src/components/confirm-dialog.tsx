import { useEffect, useRef } from "react";

type Props = {
  open: boolean;
  title: string;
  message?: string;
  confirmLabel: string;
  onConfirm: () => void;
  onCancel: () => void;
};

/**
 * An alert for a destructive action. A native modal <dialog> brings focus
 * trapping, Escape to cancel and an inert page behind it for free.
 */
export function ConfirmDialog({ open, title, message, confirmLabel, onConfirm, onCancel }: Props) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      className="alert"
      aria-labelledby="alert-title"
      aria-describedby={message ? "alert-message" : undefined}
      onCancel={(e) => {
        e.preventDefault();
        onCancel();
      }}
      // A click on the backdrop lands on the <dialog> itself.
      onClick={(e) => e.target === e.currentTarget && onCancel()}
    >
      <h2 id="alert-title" className="alert__title">
        {title}
      </h2>
      {message && (
        <p id="alert-message" className="alert__message">
          {message}
        </p>
      )}
      <div className="alert__actions">
        {/* Cancel takes focus first, so Return never confirms by accident. */}
        <button className="button" onClick={onCancel} autoFocus>
          Cancel
        </button>
        <button className="button button--danger" onClick={onConfirm}>
          {confirmLabel}
        </button>
      </div>
    </dialog>
  );
}

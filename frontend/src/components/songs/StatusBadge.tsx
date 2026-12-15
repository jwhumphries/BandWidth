import type {SongStatus} from '../../api/types';

// Typed loosely so a status the client does not know yet still renders.
const labels: Record<string, string | undefined> = {
  not_learned: 'Not learned',
  learning: 'Learning',
  learned: 'Learned',
  nailed: 'Nailed!',
} satisfies Record<SongStatus, string>;

export function StatusBadge({status}: {status: SongStatus}) {
  return (
    <span className={`status-chip status-chip-${status}`}>
      {labels[status] ?? status}
    </span>
  );
}

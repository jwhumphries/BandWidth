import type {SongStatus} from '../../api/types';

const labels: Record<SongStatus, string> = {
  not_learned: 'Not learned',
  learning: 'Learning',
  learned: 'Learned',
  nailed: 'Nailed!',
};

export function StatusBadge({status}: {status: SongStatus}) {
  return (
    <span className={`status-chip status-chip-${status}`}>
      {labels[status]}
    </span>
  );
}

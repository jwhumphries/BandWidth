import {FolderTree, Link2, Repeat} from 'lucide-react';
import {useState} from 'react';
import type {SubmitEvent} from 'react';
import {Link, useNavigate, useParams} from 'react-router';
import {BandFolderPicker} from '../components/bands/BandFolderPicker';
import {DatePicker} from '../components/DatePicker';
import {ConfirmModal} from '../components/songs/ConfirmModal';
import {useBand} from '../api/bands';
import {
  useBandSong,
  useCreateBandResource,
  useDeleteBandResource,
  useDeleteBandSong,
  useLogBandRehearsal,
  useUpdateBandSong,
} from '../api/bandsongs';
import {localToday} from '../lib/dates';
import type {SongStatus} from '../api/types';

interface SongDraft {
  // Route params change without remounting, so a draft belongs to one song.
  key: string;
  title: string;
  artist: string;
  notes: string;
}

const statusOptions: Array<{value: SongStatus; label: string}> = [
  {value: 'not_learned', label: 'Not learned'},
  {value: 'learning', label: 'Learning'},
  {value: 'learned', label: 'Learned'},
  {value: 'nailed', label: 'Nailed!'},
];

export function BandSongPage() {
  const {id: idParam, songId: songParam} = useParams();
  const bandId = Number(idParam);
  const songId = Number(songParam);
  const navigate = useNavigate();
  const {data: band} = useBand(bandId);
  const {data: song, isPending, isError, error} = useBandSong(bandId, songId);
  const updateSong = useUpdateBandSong(bandId, songId);
  const deleteSong = useDeleteBandSong(bandId);
  const logRehearsal = useLogBandRehearsal(bandId, songId);
  const createResource = useCreateBandResource(bandId, songId);
  const deleteResource = useDeleteBandResource(bandId, songId);

  const [draft, setDraft] = useState<SongDraft | null>(null);
  const [resUrl, setResUrl] = useState('');
  const [resLabel, setResLabel] = useState('');
  const [confirming, setConfirming] = useState(false);
  const [backfill, setBackfill] = useState('');

  if (isPending) {
    return (
      <div className="flex justify-center py-12">
        <span className="loading loading-spinner" aria-label="Loading" />
      </div>
    );
  }
  if (isError) {
    return (
      <div className="flex flex-col items-center gap-4 py-12">
        <p>{error.message}</p>
        <Link className="btn btn-ghost" to={`/bands/${bandId}`}>
          Back to band
        </Link>
      </div>
    );
  }

  const draftKey = `${bandId}:${songId}`;
  const form: SongDraft =
    draft?.key === draftKey
      ? draft
      : {
          key: draftKey,
          title: song.title,
          artist: song.artist,
          notes: song.notes,
        };
  const {title, artist, notes} = form;
  const canEdit = band ? band.myRole !== 'viewer' : false;

  const save = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    updateSong.mutate(
      {title, artist, notes},
      {onSuccess: () => setDraft(null)},
    );
  };
  const addResource = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    createResource.mutate(
      {url: resUrl, label: resLabel},
      {
        onSuccess: () => {
          setResUrl('');
          setResLabel('');
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-6">
      <Link className="link text-sm" to={`/bands/${bandId}`}>
        ← {band?.name ?? 'Band'}
      </Link>

      {canEdit ? (
        <form className="card bg-base-100 shadow" onSubmit={save}>
          <div className="card-body">
            <label className="label" htmlFor="title">
              Title
            </label>
            <input
              id="title"
              className="input w-full"
              value={title}
              onChange={e => {
                setDraft({...form, title: e.target.value});
              }}
              required
            />
            <label className="label" htmlFor="artist">
              Artist
            </label>
            <input
              id="artist"
              className="input w-full"
              value={artist}
              onChange={e => {
                setDraft({...form, artist: e.target.value});
              }}
            />
            <label className="label" htmlFor="status">
              Status
            </label>
            <select
              id="status"
              className="select w-full"
              value={song.status}
              onChange={e =>
                updateSong.mutate({status: e.target.value as SongStatus})
              }
            >
              {statusOptions.map(o => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
            <label className="label" htmlFor="notes">
              Band notes
            </label>
            <textarea
              id="notes"
              className="textarea min-h-32 w-full"
              value={notes}
              onChange={e => {
                setDraft({...form, notes: e.target.value});
              }}
            />
            {updateSong.error && (
              <div role="alert" className="alert alert-error">
                {updateSong.error.message}
              </div>
            )}
            <div className="card-actions justify-end">
              <button
                type="submit"
                className="btn btn-primary"
                disabled={updateSong.isPending}
              >
                Save
              </button>
            </div>
          </div>
        </form>
      ) : (
        <div className="card bg-base-100 shadow">
          <div className="card-body">
            <h1 className="text-2xl font-bold">{song.title}</h1>
            <p className="text-base-content/60">{song.artist || '—'}</p>
            <p>
              Status: <span className="badge">{song.status}</span>
            </p>
            {song.notes && <p className="whitespace-pre-wrap">{song.notes}</p>}
          </div>
        </div>
      )}

      <section className="card bg-base-100 shadow">
        <div className="card-body">
          <h2 className="card-title">
            <Repeat className="text-primary size-5" />
            Rehearsals
          </h2>
          <p>
            {song.rehearsalCount} rehearsals
            {song.lastRehearsedAt && <> · last on {song.lastRehearsedAt}</>}
          </p>
          {canEdit && (
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                className="btn btn-outline"
                onClick={() => logRehearsal.mutate({date: localToday()})}
              >
                Rehearsed today
              </button>
              <DatePicker
                value={backfill}
                onChange={setBackfill}
                aria-label="Backfill date"
              />
              <button
                type="button"
                className="btn btn-ghost"
                disabled={!backfill}
                onClick={() =>
                  logRehearsal.mutate(
                    {date: backfill},
                    {onSuccess: () => setBackfill('')},
                  )
                }
              >
                Log past day
              </button>
            </div>
          )}
          {logRehearsal.error && (
            <div role="alert" className="alert alert-error">
              {logRehearsal.error.message}
            </div>
          )}
        </div>
      </section>

      <section className="card bg-base-100 shadow">
        <div className="card-body">
          <h2 className="card-title">
            <Link2 className="text-primary size-5" />
            Band links
          </h2>
          <ul className="flex flex-col gap-1">
            {song.resources.map(r => (
              <li key={r.id} className="flex items-center gap-2">
                <a
                  className="link min-w-0 flex-1 truncate"
                  href={r.url}
                  target="_blank"
                  rel="noreferrer noopener"
                >
                  {r.label || r.url}
                </a>
                {canEdit && (
                  <button
                    type="button"
                    className="btn btn-ghost btn-xs"
                    aria-label={`Remove ${r.label || r.url}`}
                    onClick={() => deleteResource.mutate(r.id)}
                  >
                    ✕
                  </button>
                )}
              </li>
            ))}
          </ul>
          {canEdit && (
            <form className="flex flex-wrap gap-2" onSubmit={addResource}>
              <input
                className="input input-sm min-w-0 flex-1"
                placeholder="https://…"
                aria-label="Band resource URL"
                value={resUrl}
                onChange={e => setResUrl(e.target.value)}
                required
              />
              <input
                className="input input-sm w-32"
                placeholder="Label"
                aria-label="Band resource label"
                value={resLabel}
                onChange={e => setResLabel(e.target.value)}
              />
              <button
                type="submit"
                className="btn btn-sm"
                disabled={createResource.isPending}
              >
                Add link
              </button>
            </form>
          )}
        </div>
      </section>

      <section className="card bg-base-100 shadow">
        <div className="card-body">
          <h2 className="card-title">
            <FolderTree className="text-primary size-5" />
            Folders
          </h2>
          <BandFolderPicker bandId={bandId} songId={songId} canEdit={canEdit} />
        </div>
      </section>

      {canEdit && (
        <section className="card bg-base-100 shadow">
          <div className="card-body">
            <h2 className="card-title">Danger zone</h2>
            <div className="card-actions">
              <button
                type="button"
                className="btn btn-error btn-outline"
                onClick={() => setConfirming(true)}
              >
                Delete song
              </button>
            </div>
          </div>
        </section>
      )}

      <ConfirmModal
        open={confirming}
        title="Delete band song"
        message={`Delete "${song.title}" from the band? Each member who personally tracked it keeps a personal copy.`}
        confirmLabel="Delete"
        onConfirm={() =>
          deleteSong.mutate(song.id, {
            onSuccess: () => void navigate(`/bands/${bandId}`),
          })
        }
        onCancel={() => setConfirming(false)}
      />
    </div>
  );
}

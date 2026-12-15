import {ArrowLeft, FolderTree, Link2, Repeat, Trash2} from 'lucide-react';
import {useState} from 'react';
import type {SubmitEvent} from 'react';
import {Link, useNavigate, useParams} from 'react-router';
import {DatePicker} from '../components/DatePicker';
import {FolderPicker} from '../components/folders/FolderPicker';
import {BandSection} from '../components/songs/BandSection';
import {ConfirmModal} from '../components/songs/ConfirmModal';
import {ResourceList} from '../components/songs/ResourceList';
import {
  useDeleteSong,
  useLogPractice,
  useSong,
  useUpdateSong,
} from '../api/songs';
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

export function SongPage() {
  const {id: idParam} = useParams();
  const id = Number(idParam);
  const navigate = useNavigate();
  const {data: song, isPending, isError, error, refetch} = useSong(id);
  const updateSong = useUpdateSong(id);
  const deleteSong = useDeleteSong();
  const logPractice = useLogPractice();

  const [draft, setDraft] = useState<SongDraft | null>(null);
  const [backfill, setBackfill] = useState('');
  const [confirming, setConfirming] = useState(false);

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
        <div className="flex gap-2">
          <button type="button" className="btn" onClick={() => void refetch()}>
            Retry
          </button>
          <Link className="btn btn-ghost" to="/">
            Back to library
          </Link>
        </div>
      </div>
    );
  }

  const draftKey = String(id);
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
  const isBandSong = song.band !== undefined;

  const save = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    // A band song's title/artist are band-owned; sending them (even
    // unchanged) makes the server reject the whole update with 403.
    updateSong.mutate(isBandSong ? {notes} : {title, artist, notes}, {
      onSuccess: () => setDraft(null),
    });
  };

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <Link
        to="/"
        className="text-base-content/60 hover:text-base-content inline-flex w-fit items-center gap-1.5 text-sm font-medium transition-colors"
      >
        <ArrowLeft className="size-4" />
        Library
      </Link>
      <form
        className="card bg-base-100 border-base-300/60 border shadow-sm"
        onSubmit={save}
      >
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
            disabled={isBandSong}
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
            disabled={isBandSong}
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
            Notes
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

      {song.band && <BandSection band={song.band} />}

      <section className="card bg-base-100 border-base-300/60 border shadow-sm">
        <div className="card-body">
          <h2 className="card-title">
            <Repeat className="text-primary size-5" />
            Practice
          </h2>
          <p className="text-base-content/70 font-mono text-sm">
            {song.practiceCount} days practiced
            {song.lastPracticedAt && <> · last on {song.lastPracticedAt}</>}
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              className="btn btn-outline"
              onClick={() => logPractice.mutate({id, date: localToday()})}
            >
              Practiced today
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
                logPractice.mutate(
                  {id, date: backfill},
                  {onSuccess: () => setBackfill('')},
                )
              }
            >
              Log past day
            </button>
          </div>
          {logPractice.error && (
            <div role="alert" className="alert alert-error">
              {logPractice.error.message}
            </div>
          )}
        </div>
      </section>

      <section className="card bg-base-100 border-base-300/60 border shadow-sm">
        <div className="card-body">
          <h2 className="card-title">
            <Link2 className="text-primary size-5" />
            Links
          </h2>
          <ResourceList songId={id} resources={song.resources} />
        </div>
      </section>

      <section className="card bg-base-100 border-base-300/60 border shadow-sm">
        <div className="card-body">
          <h2 className="card-title">
            <FolderTree className="text-primary size-5" />
            Folders
          </h2>
          <FolderPicker songId={id} />
        </div>
      </section>

      {!isBandSong && (
        <section className="border-error/30 bg-error/5 rounded-box border">
          <div className="card-body">
            <h2 className="text-error/90 text-sm font-semibold tracking-wide uppercase">
              Danger zone
            </h2>
            <div className="card-actions">
              <button
                type="button"
                className="btn btn-error btn-outline gap-1.5"
                onClick={() => setConfirming(true)}
              >
                <Trash2 className="size-4" />
                Delete song
              </button>
            </div>
          </div>
        </section>
      )}

      <ConfirmModal
        open={confirming}
        title="Delete song"
        message={`Delete "${song.title}" and all of its notes, links, and practice history?`}
        confirmLabel="Delete"
        onConfirm={() =>
          deleteSong.mutate(id, {onSuccess: () => void navigate('/')})
        }
        onCancel={() => setConfirming(false)}
      />
    </div>
  );
}

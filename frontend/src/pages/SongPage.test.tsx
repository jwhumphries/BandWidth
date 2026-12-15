import {screen, waitFor} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {beforeEach, describe, expect, it, vi} from 'vitest';
import {Link, Route, Routes} from 'react-router';
import {renderWithProviders} from '../test/utils';
import {SongPage} from './SongPage';

const detail = {
  id: 1,
  title: 'Wonderwall',
  artist: 'Oasis',
  status: 'learning',
  notes: 'capo 2',
  resources: [{id: 5, url: 'https://example.com/tab', label: 'tab'}],
  lastPracticedAt: '2026-06-10',
  practiceCount: 3,
};

function jsonResponse(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {status});
}

function renderSongPage() {
  return renderWithProviders(
    <Routes>
      <Route path="/songs/:id" element={<SongPage />} />
      <Route path="/" element={<p>home</p>} />
    </Routes>,
    {route: '/songs/1'},
  );
}

describe('SongPage', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockImplementation((input: RequestInfo | URL, init?: RequestInit) => {
          const url = String(input);
          if (init?.method === 'PATCH') {
            return Promise.resolve(
              jsonResponse(200, {...detail, status: 'learned'}),
            );
          }
          if (init?.method === 'DELETE') {
            return Promise.resolve(new Response(null, {status: 204}));
          }
          if (url.includes('/api/folders')) {
            return Promise.resolve(jsonResponse(200, []));
          }
          return Promise.resolve(jsonResponse(200, detail));
        }),
    );
  });

  it('renders identity, notes, resources, and practice stats', async () => {
    renderSongPage();
    expect(await screen.findByDisplayValue('Wonderwall')).toBeInTheDocument();
    expect(screen.getByDisplayValue('capo 2')).toBeInTheDocument();
    expect(screen.getByText(/example\.com/)).toBeInTheDocument();
    expect(screen.getByText(/3 days practiced/i)).toBeInTheDocument();
    expect(screen.getByText(/2026-06-10/)).toBeInTheDocument();
  });

  it('changes status via the select', async () => {
    renderSongPage();
    await screen.findByDisplayValue('Wonderwall');
    await userEvent.selectOptions(screen.getByLabelText(/status/i), 'learned');
    await waitFor(() => {
      const calls = vi.mocked(fetch).mock.calls;
      expect(
        calls.some(
          ([, init]) =>
            init?.method === 'PATCH' && String(init.body).includes('learned'),
        ),
      ).toBe(true);
    });
  });

  it('deletes with confirmation and navigates home', async () => {
    renderSongPage();
    await screen.findByDisplayValue('Wonderwall');
    await userEvent.click(screen.getByRole('button', {name: /delete song/i}));
    await userEvent.click(screen.getByRole('button', {name: /^delete$/i}));
    await waitFor(() => expect(screen.getByText('home')).toBeInTheDocument());
  });
});

describe('SongPage band song', () => {
  const bandDetail = {
    id: 2,
    title: 'Shared Tune',
    artist: 'The Band',
    status: 'not_learned',
    notes: '',
    resources: [],
    lastPracticedAt: '',
    practiceCount: 0,
    band: {
      bandId: 7,
      bandName: 'The Quietones',
      status: 'nailed',
      notes: 'band notes here',
      resources: [{id: 1, url: 'https://example.com/band', label: 'band tab'}],
      lastRehearsedAt: '2026-06-10',
      rehearsalCount: 9,
    },
  };

  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockImplementation((input: RequestInfo | URL, init?: RequestInit) => {
          const url = String(input);
          if (init?.method === 'PATCH') {
            return Promise.resolve(jsonResponse(200, bandDetail));
          }
          if (url.includes('/api/folders')) {
            return Promise.resolve(
              jsonResponse(200, [
                {id: 1, name: 'Faves', position: 1, songIds: []},
              ]),
            );
          }
          return Promise.resolve(jsonResponse(200, bandDetail));
        }),
    );
  });

  function renderBandSong() {
    return renderWithProviders(
      <Routes>
        <Route path="/songs/:id" element={<SongPage />} />
        <Route path="/" element={<p>home</p>} />
      </Routes>,
      {route: '/songs/2'},
    );
  }

  it('shows the read-only band section and locks identity', async () => {
    renderBandSong();
    expect(await screen.findByText(/The Quietones/)).toBeInTheDocument();
    expect(screen.getByText(/band notes here/)).toBeInTheDocument();
    expect(screen.getByText(/9 rehearsals/i)).toBeInTheDocument();
    // The title input is disabled (band owns identity).
    expect(screen.getByLabelText(/title/i)).toBeDisabled();
    // No delete control for band songs in the personal view.
    expect(
      screen.queryByRole('button', {name: /delete song/i}),
    ).not.toBeInTheDocument();
    // The member can still file a band song into their personal folders.
    expect(await screen.findByText('Faves')).toBeInTheDocument();
    expect(screen.getByRole('checkbox', {name: 'Faves'})).not.toBeChecked();
  });

  it('saves personal notes without sending band-owned title/artist', async () => {
    renderBandSong();
    await screen.findByDisplayValue('Shared Tune');
    await userEvent.type(screen.getByLabelText(/notes/i), 'my capo position');
    await userEvent.click(screen.getByRole('button', {name: /save/i}));
    await waitFor(() => {
      const patch = vi
        .mocked(fetch)
        .mock.calls.find(([, init]) => init?.method === 'PATCH');
      expect(patch).toBeDefined();
      const body = JSON.parse(String(patch![1]?.body)) as Record<
        string,
        unknown
      >;
      expect(body.notes).toBe('my capo position');
      expect(body).not.toHaveProperty('title');
      expect(body).not.toHaveProperty('artist');
    });
  });
});

describe('SongPage route change', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes('/api/folders')) {
          return Promise.resolve(jsonResponse(200, []));
        }
        if (url.endsWith('/api/songs/2')) {
          return Promise.resolve(
            jsonResponse(200, {
              ...detail,
              id: 2,
              title: 'Champagne Supernova',
              notes: 'open tuning',
            }),
          );
        }
        return Promise.resolve(jsonResponse(200, detail));
      }),
    );
  });

  it('drops an unsaved draft when the route moves to another song', async () => {
    renderWithProviders(
      <>
        <Link to="/songs/2">Next song</Link>
        <Routes>
          <Route path="/songs/:id" element={<SongPage />} />
        </Routes>
      </>,
      {route: '/songs/1'},
    );
    const title = await screen.findByDisplayValue('Wonderwall');
    await userEvent.clear(title);
    await userEvent.type(title, 'Unsaved');
    expect(screen.getByDisplayValue('Unsaved')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('link', {name: 'Next song'}));

    expect(
      await screen.findByDisplayValue('Champagne Supernova'),
    ).toBeInTheDocument();
    expect(screen.getByDisplayValue('open tuning')).toBeInTheDocument();
    expect(screen.queryByDisplayValue('Unsaved')).not.toBeInTheDocument();
  });
});

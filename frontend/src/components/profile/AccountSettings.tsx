import {useState} from 'react';
import type {SubmitEvent} from 'react';
import {useMe, useUpdateMe} from '../../api/auth';

export function AccountSettings() {
  const {data: user} = useMe();
  const updateMe = useUpdateMe();
  const [saved, setSaved] = useState(false);
  const [draft, setDraft] = useState<{username: string; email: string} | null>(
    null,
  );
  const username = draft?.username ?? user?.username ?? '';
  const email = draft?.email ?? user?.email ?? '';

  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    setSaved(false);
    updateMe.mutate(
      {username, email},
      {
        onSuccess: () => {
          setSaved(true);
          setDraft(null);
        },
      },
    );
  };

  return (
    <section className="card bg-base-100 shadow">
      <form className="card-body" onSubmit={submit}>
        <h2 className="card-title">Account</h2>
        <label className="label" htmlFor="username">
          Username
        </label>
        <input
          id="username"
          className="input w-full"
          value={username}
          onChange={e => {
            setSaved(false);
            setDraft({username: e.target.value, email});
          }}
          disabled={updateMe.isPending}
          required
        />
        <label className="label" htmlFor="email">
          Email
        </label>
        <input
          id="email"
          type="email"
          className="input w-full"
          value={email}
          onChange={e => {
            setSaved(false);
            setDraft({username, email: e.target.value});
          }}
          disabled={updateMe.isPending}
          required
        />
        {updateMe.error && (
          <div role="alert" className="alert alert-error">
            {updateMe.error.message}
          </div>
        )}
        {saved && (
          <div role="status" className="alert alert-success">
            Saved
          </div>
        )}
        <div className="card-actions justify-end">
          <button
            type="submit"
            className="btn btn-primary"
            disabled={updateMe.isPending}
          >
            Save
          </button>
        </div>
      </form>
    </section>
  );
}

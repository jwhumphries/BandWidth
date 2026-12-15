import {useEffect, useState} from 'react';
import type {SubmitEvent} from 'react';
import {useMe, useUpdateMe} from '../../api/auth';

export function AccountSettings() {
  const {data: user} = useMe();
  const updateMe = useUpdateMe();
  const [username, setUsername] = useState('');
  const [email, setEmail] = useState('');
  const [saved, setSaved] = useState(false);
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    if (user && !dirty) {
      setUsername(user.username);
      setEmail(user.email);
    }
  }, [user, dirty]);

  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    setSaved(false);
    updateMe.mutate(
      {username, email},
      {
        onSuccess: () => {
          setSaved(true);
          setDirty(false);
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
            setDirty(true);
            setUsername(e.target.value);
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
            setDirty(true);
            setEmail(e.target.value);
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
          <button type="submit" className="btn btn-primary" disabled={updateMe.isPending}>
            Save
          </button>
        </div>
      </form>
    </section>
  );
}

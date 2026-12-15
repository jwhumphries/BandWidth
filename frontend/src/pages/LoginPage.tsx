import {useState} from 'react';
import type {SubmitEvent} from 'react';
import {Link, useNavigate, useSearchParams} from 'react-router';
import {useAuthFeatures, useLogin} from '../api/auth';
import {Logo} from '../components/Logo';
import {focusOnMount} from '../lib/focus';
import {safeRedirect} from '../lib/redirect';

export function LoginPage() {
  const [login, setLogin] = useState('');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [totpRequired, setTotpRequired] = useState(false);
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const redirect = safeRedirect(params.get('redirect'));
  const redirectQuery =
    redirect === '/' ? '' : `?redirect=${encodeURIComponent(redirect)}`;
  const loginMutation = useLogin();
  const {data: features} = useAuthFeatures();

  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    loginMutation.mutate(
      {login, password, ...(totpCode ? {totpCode} : {})},
      {
        onSuccess: () => void navigate(redirect),
        onError: err => {
          if ((err.body as {totpRequired?: boolean} | null)?.totpRequired) {
            setTotpRequired(true);
          }
        },
      },
    );
  };

  const error =
    loginMutation.error &&
    !(loginMutation.error.body as {totpRequired?: boolean} | null)?.totpRequired
      ? loginMutation.error.message
      : null;

  return (
    <main className="hero bg-base-200 flex-1">
      <div className="hero-content w-full max-w-sm flex-col">
        <div className="flex flex-col items-center gap-3">
          <span className="bg-primary text-primary-content grid size-14 place-items-center rounded-box shadow-lg">
            <Logo className="size-8" />
          </span>
          <h1 className="font-display text-4xl font-bold tracking-tight">
            Band<span className="text-primary">Width</span>
          </h1>
          <p className="text-base-content/55 text-sm">
            Practice tracking for musicians and bands
          </p>
        </div>
        <form
          className="card bg-base-100 border-base-300/60 w-full border p-6 shadow-xl"
          onSubmit={submit}
        >
          <fieldset className="fieldset">
            <label className="label" htmlFor="login">
              Username or email
            </label>
            <input
              id="login"
              className="input w-full"
              value={login}
              onChange={e => setLogin(e.target.value)}
              required
            />
            <label className="label" htmlFor="password">
              Password
            </label>
            <input
              id="password"
              type="password"
              className="input w-full"
              value={password}
              onChange={e => setPassword(e.target.value)}
              required
            />
            {totpRequired && (
              <>
                <label className="label" htmlFor="totp">
                  Two-factor code
                </label>
                <input
                  id="totp"
                  className="input w-full"
                  value={totpCode}
                  onChange={e => setTotpCode(e.target.value)}
                  placeholder="123456 or backup code"
                  autoComplete="one-time-code"
                  ref={focusOnMount}
                />
              </>
            )}
            {error && (
              <div role="alert" className="alert alert-error mt-2">
                {error}
              </div>
            )}
            <button
              type="submit"
              className="btn btn-primary mt-4"
              disabled={loginMutation.isPending}
            >
              Log in
            </button>
          </fieldset>
        </form>
        <p className="text-sm">
          No account?{' '}
          <Link className="link" to={`/signup${redirectQuery}`}>
            Sign up
          </Link>
          {features?.passwordReset && (
            <>
              {' · '}
              <Link className="link" to="/forgot-password">
                Forgot password?
              </Link>
            </>
          )}
        </p>
      </div>
    </main>
  );
}

import { Link, NavLink, Outlet } from 'react-router'
import { useAuth } from '../auth/context'

export function Layout() {
  const { user, loading } = useAuth()

  return (
    <div className="shell">
      <header className="header">
        <Link to="/" className="brand">
          Brocoli <span aria-hidden="true">&amp;</span>
          <span className="visually-hidden">and</span> Ciruela
        </Link>
        <nav aria-label="Main">
          {loading ? null : user ? (
            <>
              {user.role === 'member' && (
                <>
                  <NavLink to="/assistant">Assistant</NavLink>
                  <NavLink to="/items">My items</NavLink>
                </>
              )}
              {user.role === 'association' && <NavLink to="/association">My association</NavLink>}
              {user.role === 'staff' && <NavLink to="/staff">Review associations</NavLink>}
              <NavLink to="/account">{user.display_name}</NavLink>
            </>
          ) : (
            <>
              <NavLink to="/login">Log in</NavLink>
              <NavLink to="/signup" className="button button-small">
                Sign up
              </NavLink>
            </>
          )}
        </nav>
      </header>
      <main className="main">
        <Outlet />
      </main>
      <footer className="footer muted">Unused pet gear, a second life at local animal associations.</footer>
    </div>
  )
}

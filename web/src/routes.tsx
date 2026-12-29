import type { RouteObject } from 'react-router'
import { RequireAuth } from './auth/RequireAuth'
import { RequireRole } from './auth/RequireRole'
import { Layout } from './components/Layout'
import { AccountPage } from './pages/AccountPage'
import { AssociationPage } from './pages/AssociationPage'
import { AssociationSignupPage } from './pages/AssociationSignupPage'
import { AssistantPage } from './pages/AssistantPage'
import { FriendsPage } from './pages/FriendsPage'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { MyItemsPage } from './pages/MyItemsPage'
import { NetworkPage } from './pages/NetworkPage'
import { NewItemPage } from './pages/NewItemPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { OfferItemPage } from './pages/OfferItemPage'
import { SignupPage } from './pages/SignupPage'
import { StaffPage } from './pages/StaffPage'

// Shared by the browser router (App) and the memory router in tests.
export const routes: RouteObject[] = [
  {
    element: <Layout />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'login', element: <LoginPage /> },
      { path: 'signup', element: <SignupPage /> },
      { path: 'associations/signup', element: <AssociationSignupPage /> },
      {
        element: <RequireAuth />,
        children: [
          { path: 'account', element: <AccountPage /> },
          {
            element: <RequireRole roles={['member']} />,
            children: [
              { path: 'items', element: <MyItemsPage /> },
              { path: 'assistant', element: <AssistantPage /> },
              { path: 'items/new', element: <NewItemPage /> },
              { path: 'items/:itemId/offer', element: <OfferItemPage /> },
              { path: 'friends', element: <FriendsPage /> },
              { path: 'network', element: <NetworkPage /> },
            ],
          },
          {
            element: <RequireRole roles={['association']} />,
            children: [{ path: 'association', element: <AssociationPage /> }],
          },
          {
            element: <RequireRole roles={['staff']} />,
            children: [{ path: 'staff', element: <StaffPage /> }],
          },
        ],
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]

import type { RouteObject } from 'react-router'
import { RequireAuth } from './auth/RequireAuth'
import { Layout } from './components/Layout'
import { AccountPage } from './pages/AccountPage'
import { AssistantPage } from './pages/AssistantPage'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { MyItemsPage } from './pages/MyItemsPage'
import { NewItemPage } from './pages/NewItemPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { OfferItemPage } from './pages/OfferItemPage'
import { SignupPage } from './pages/SignupPage'

// Shared by the browser router (App) and the memory router in tests.
export const routes: RouteObject[] = [
  {
    element: <Layout />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'login', element: <LoginPage /> },
      { path: 'signup', element: <SignupPage /> },
      {
        element: <RequireAuth />,
        children: [
          { path: 'account', element: <AccountPage /> },
          { path: 'items', element: <MyItemsPage /> },
          { path: 'assistant', element: <AssistantPage /> },
          { path: 'items/new', element: <NewItemPage /> },
          { path: 'items/:itemId/offer', element: <OfferItemPage /> },
        ],
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]

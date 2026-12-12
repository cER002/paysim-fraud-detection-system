import { Route, Routes } from "react-router"
import RunDetailsPage from "./pages/RunDetailsPage"
import RunHistoryPage from "./pages/RunHistoryPage"
import RunPredictionsPage from "./pages/RunPredictionsPage"
import TransactionsPage from "./pages/TransactionsPage"
import ModelsPage from "./pages/ModelsPage"
import NotFoundPage from "./pages/NotFoundPage"
import AppShell from "./components/layout/AppShell"

export function App() {
  return (
    <Routes>
      <Route path="/" element={<AppShell />}>
        <Route index element={<RunPredictionsPage />} />
        <Route path="runs" element={<RunHistoryPage />} />
        <Route path="runs/:runID" element={<RunDetailsPage />} />
        <Route path="transactions" element={<TransactionsPage />} />
        <Route path="models" element={<ModelsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  )
}

export default App

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router";
import "@fontsource-variable/inter";
import "@fontsource-variable/manrope";
import "./styles.css";
import { Home } from "./pages/home";
import { GamePage } from "./pages/game-page";

const router = createBrowserRouter([
  { path: "/", element: <Home /> },
  { path: "/g/:id", element: <GamePage /> },
]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);

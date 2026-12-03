import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { Layout } from "./components/Layout";
import { About } from "./pages/About";
import { Home } from "./pages/Home";
import { Report } from "./pages/Report";
import { Result } from "./pages/Result";
import { Link, usePath } from "./router";

function NotFound() {
  return (
    <div className="mx-auto max-w-xl text-center">
      <h1 className="text-2xl font-semibold">Page not found</h1>
      <p className="mt-2 text-stone-600 dark:text-stone-400">
        <Link to="/" className="underline">
          Check a domain
        </Link>{" "}
        instead.
      </p>
    </div>
  );
}

function App() {
  const path = usePath();
  useEffect(() => {
    if (path === "/") document.title = "PQ TLS Checker";
  }, [path]);

  let page;
  const check = path.match(/^\/check\/([^/]+)\/?$/);
  if (path === "/") page = <Home />;
  else if (check) page = <Result rawHost={check[1]} />;
  else if (path === "/report") page = <Report />;
  else if (path === "/about") page = <About />;
  else page = <NotFound />;

  return <Layout>{page}</Layout>;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);

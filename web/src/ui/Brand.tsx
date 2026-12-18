import { Link } from "react-router-dom";

function Name() {
  return (
    <span>
      Model <span className="brand-accent">Shelf</span>
    </span>
  );
}

/** The logo in the page header: the mark and the name, linking home. */
export function Brand() {
  return (
    <Link to="/" className="brand">
      <img src="/logo.svg" alt="" width={28} height={28} />
      <Name />
    </Link>
  );
}

/** Footer under every page: the mark, the version and the build date. */
export function AppFooter() {
  return (
    <footer className="app-footer">
      <span className="brand brand-small">
        <img src="/logo.svg" alt="" width={18} height={18} />
        <Name />
      </span>
      <span>v{__APP_VERSION__}</span>
      <span>
        built <time dateTime={__BUILD_DATE__}>{__BUILD_DATE__}</time>
      </span>
    </footer>
  );
}

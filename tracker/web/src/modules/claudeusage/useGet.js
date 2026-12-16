import { useEffect, useState } from "react";
import { api, apiMsg } from "../../api.js";

/** One GET through the app's api(): { data, error } while it loads both are null. */
export function useGet(url) {
  const [state, setState] = useState({ data: null, error: null });
  useEffect(() => {
    let live = true;
    api("GET", url).then((r) => { if (live) setState(r.ok ? { data: r.data, error: null } : { data: null, error: apiMsg(r) }); });
    return () => { live = false; };
  }, [url]);
  return state;
}

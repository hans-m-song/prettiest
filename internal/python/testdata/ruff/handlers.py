def fetch_or_default(key):
    try:
        return fetch(key)
    except:
        return None


def read_or_raise(path):
    try:
        return read(path)
    except:
        record_failure(path)
        raise


def ignored(key):
    try:
        return fetch(key)
    except:  # noqa: E722
        return None


def typed(key):
    try:
        return fetch(key)
    except (KeyError, ValueError):
        return None

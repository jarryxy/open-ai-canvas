package sync

type Status string

const (
	Equal    Status = "equal"
	Push     Status = "push"
	Pull     Status = "pull"
	Create   Status = "create"
	Conflict Status = "conflict"
	Missing  Status = "missing"
	Deleted  Status = "remote_deleted"
)

func Compare(base, local, remote string, hasBase, hasLocal, hasRemote bool) Status {
	if !hasLocal {
		return Missing
	}
	if !hasRemote {
		if hasBase {
			return Deleted
		}
		return Create
	}
	if local == remote {
		return Equal
	}
	if !hasBase {
		return Conflict
	}
	if local == base {
		return Pull
	}
	if remote == base {
		return Push
	}
	return Conflict
}

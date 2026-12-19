package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"time"

	"github.com/runtipi/cli/internal/components"
	"github.com/runtipi/cli/internal/types"
	"github.com/runtipi/cli/internal/utils"
)

type appJob struct {
	RequestID    string `json:"requestId"`
	Status       string `json:"status"`
	Phase        string `json:"phase"`
	FilesCopied  int64  `json:"filesCopied"`
	BytesCopied  int64  `json:"bytesCopied"`
	ArchiveBytes int64  `json:"archiveBytes"`
	Message      string `json:"message"`
}

func pollAppJob(ctx context.Context, interval time.Duration, fetch func() (*appJob, error), progress func(*appJob)) (*appJob, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		job, err := fetch()
		if err != nil {
			return nil, err
		}
		if job == nil {
			return nil, fmt.Errorf("job record is unavailable")
		}

		progress(job)
		switch job.Status {
		case "succeeded":
			return job, nil
		case "failed", "cancelled":
			if job.Message == "" {
				return job, fmt.Errorf("operation %s", job.Status)
			}
			return job, fmt.Errorf("%s", job.Message)
		case "accepted", "queued", "running", "cancelling":
		default:
			return job, fmt.Errorf("unknown job status %q", job.Status)
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func handleAppJobResponse(args types.AppArgs, spin *components.Spinner, resp *http.Response, err error, successMessage, errorMessage string) error {
	defer spin.Finish()
	if err != nil {
		spin.Fail(errorMessage)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		spin.Fail(errorMessage)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, body)
	}

	var request AppResponseBody
	if err := json.NewDecoder(resp.Body).Decode(&request); err != nil {
		spin.Fail(errorMessage)
		return fmt.Errorf("invalid job response: %w", err)
	}

	if request.RequestID == "" {
		spin.Fail(errorMessage)
		return fmt.Errorf("missing request ID")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	base := utils.GetAPIBaseURL("app-lifecycle") + "/" + url.PathEscape(args.ID)
	jobURL := base + "/operations/" + url.PathEscape(request.RequestID)
	showProgress := args.Command == types.AppCommandUpdate || args.Command == types.AppCommandBackup
	if showProgress {
		jobURL = base + "/job?requestId=" + url.QueryEscape(request.RequestID)
	}

	job, err := pollAppJob(ctx, time.Second, func() (*appJob, error) {
		response, err := utils.APIRequestWithContext(ctx, jobURL, "GET", "")
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("failed to read job progress (HTTP %d)", response.StatusCode)
		}

		var body struct {
			Job *appJob `json:"job"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			return nil, err
		}
		if body.Job == nil || body.Job.RequestID != request.RequestID {
			return nil, fmt.Errorf("no matching job for request %s", request.RequestID)
		}
		return body.Job, nil
	}, func(job *appJob) {
		if showProgress {
			spin.SetMessage(fmt.Sprintf("%s: %s — %d files, %.1f MB copied, %.1f MB compressed", args.ID, job.Phase, job.FilesCopied, float64(job.BytesCopied)/1024/1024, float64(job.ArchiveBytes)/1024/1024))
		}
	})

	if job == nil {
		spin.Warn("Stopped following progress. The app operation may still be running.")
		return err
	}
	if err != nil {
		spin.Fail(errorMessage)
		return err
	}
	spin.Succeed(successMessage)
	return nil
}

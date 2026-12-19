// Command import-mongo copies the old MongoDB data (users, messages, close friends, actions)
// into the SQLite database, and downloads the users' Cloudinary images into IMAGES_DIR.
// It only reads from MongoDB.
//
//	MONGO_URI=mongodb+srv://… DB_PATH=./data/alsun.db IMAGES_DIR=./data/images go run ./cmd/import-mongo
//
// It refuses a database that already holds users unless -force is given (which replaces all
// of its data). Images already downloaded are kept, so a re-run only fetches the missing ones.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"

	"github.com/omareloui/AlsunYearbook/internal/store"
)

func main() {
	force := flag.Bool("force", false, "replace the data of a non-empty database")
	skipImages := flag.Bool("skip-images", false, "don't download the images")
	flag.Parse()
	if err := run(*force, *skipImages); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(force, skipImages bool) error {
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		return errors.New("MONGO_URI is required")
	}
	dbPath := getenv("DB_PATH", "./data/alsun.db")
	imagesDir := getenv("IMAGES_DIR", "./data/images")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetReadPreference(readpref.SecondaryPreferred()))
	if err != nil {
		return err
	}
	defer client.Disconnect(context.Background())
	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("mongo ping: %w", err)
	}
	db := client.Database(dbName(uri))
	fmt.Println("reading database", db.Name())

	var (
		users []mongoUser
		msgs  []mongoMessage
		cfs   []mongoCloseFriend
		acts  []mongoAction
	)
	for _, c := range []struct {
		name string
		out  any
	}{{"users", &users}, {"messages", &msgs}, {"closefriends", &cfs}, {"actions", &acts}} {
		cur, err := db.Collection(c.name).Find(ctx, bson.D{})
		if err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
		if err := cur.All(ctx, c.out); err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
	}
	fmt.Printf("mongo: %d users, %d messages, %d close friends, %d actions\n", len(users), len(msgs), len(cfs), len(acts))

	dump, imgs, warns := convert(users, msgs, cfs, acts)
	for _, w := range warns {
		fmt.Println("warning:", w)
	}

	if !skipImages {
		failed := download(ctx, imagesDir, imgs, &dump)
		for _, f := range failed {
			fmt.Println("warning: image:", f)
		}
	} else {
		setImageNames(imagesDir, imgs, &dump)
	}

	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Import(ctx, dump, force); err != nil {
		return err
	}
	counts, err := st.Counts(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("sqlite (%s): %d users, %d messages, %d close friends, %d actions (%d changed fields)\n",
		dbPath, counts["users"], counts["messages"], counts["close_friends"], counts["actions"], counts["action_fields"])
	return nil
}

// fileNames are the local names of a user's images: <id>.<ext> and <id>_thumb.<ext>.
func fileNames(id string, urls [2]string) (string, string) {
	return id + ext(urls[0]), id + "_thumb" + ext(urls[1])
}

func ext(u string) string {
	e := strings.ToLower(path.Ext(strings.SplitN(u, "?", 2)[0]))
	switch e {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg":
		return e
	}
	return ".jpg"
}

// setImageNames points users at images already in dir (for -skip-images).
func setImageNames(dir string, imgs images, d *store.Dump) {
	for i, u := range d.Users {
		urls, ok := imgs[u.ID]
		if !ok {
			continue
		}
		orig, thumb := fileNames(u.ID, urls)
		if fileExists(filepath.Join(dir, orig)) {
			d.Users[i].Image = orig
		}
		if fileExists(filepath.Join(dir, thumb)) {
			d.Users[i].Thumbnail = thumb
		}
	}
}

// download fetches every user's images into dir (skipping files already there) and sets the
// users' image names. A user whose download failed keeps no image; failures are returned.
func download(ctx context.Context, dir string, imgs images, d *store.Dump) []string {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return []string{err.Error()}
	}
	client := &http.Client{Timeout: 60 * time.Second}
	type job struct {
		i         int
		url, file string
		thumb     bool
	}
	var jobs []job
	for i, u := range d.Users {
		urls, ok := imgs[u.ID]
		if !ok {
			continue
		}
		orig, thumb := fileNames(u.ID, urls)
		jobs = append(jobs, job{i, urls[0], orig, false}, job{i, urls[1], thumb, true})
	}

	var (
		mu     sync.Mutex
		failed []string
		wg     sync.WaitGroup
		sem    = make(chan struct{}, 8)
		done   int
	)
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			err := fetch(ctx, client, j.url, filepath.Join(dir, j.file))
			mu.Lock()
			defer mu.Unlock()
			done++
			if done%50 == 0 || done == len(jobs) {
				fmt.Printf("images: %d/%d\n", done, len(jobs))
			}
			if err != nil {
				failed = append(failed, fmt.Sprintf("%s (user %s): %v", j.url, d.Users[j.i].ID, err))
				return
			}
			if j.thumb {
				d.Users[j.i].Thumbnail = j.file
			} else {
				d.Users[j.i].Image = j.file
			}
		}()
	}
	wg.Wait()
	return failed
}

func fetch(ctx context.Context, client *http.Client, url, dst string) error {
	if fileExists(dst) {
		return nil
	}
	var last error
	for attempt := range 3 {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			last = fmt.Errorf("status %s", resp.Status)
			if resp.StatusCode == http.StatusNotFound {
				return last
			}
			continue
		}
		tmp := dst + ".part"
		f, err := os.Create(tmp)
		if err != nil {
			resp.Body.Close()
			return err
		}
		_, err = io.Copy(f, resp.Body)
		resp.Body.Close()
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(tmp)
			last = err
			continue
		}
		return os.Rename(tmp, dst)
	}
	return last
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// dbName is the database named in the URI path, or the mongoose default "test".
func dbName(uri string) string {
	rest := uri[strings.Index(uri, "://")+3:]
	if i := strings.Index(rest, "/"); i >= 0 {
		name := strings.SplitN(rest[i+1:], "?", 2)[0]
		if name != "" {
			return name
		}
	}
	return "test"
}

func getenv(name, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return fallback
}

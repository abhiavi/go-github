// AbuseRateLimitError represents an error due to a secondary rate limit (abuse rate limit).
type AbuseRateLimitError struct {
    Response *http.Response
    RetryAfter time.Duration
    Rate *Rate
}

func (e *AbuseRateLimitError) Error() string {
    return fmt.Sprintf("secondary rate limit exceeded: %s", e.Response.Status)
}

// CheckResponse checks the API response for errors, and returns them if present.
func CheckResponse(r *http.Response, c *Client) error {
    if c.rate!= nil {
        *c.rate = Rate{
            Limit:     r.Header.Get("X-RateLimit-Limit"),
            Remaining: r.Header.Get("X-RateLimit-Remaining"),
            Reset:     r.Header.Get("X-RateLimit-Reset"),
        }
    }

    if r.StatusCode >= 200 && r.StatusCode <= 299 {
        return nil
    }

    switch r.StatusCode {
    case http.StatusUnauthorized:
        return &BadCredentialsError{err: "bad credentials"}
    case http.StatusForbidden:
        // Check for secondary rate limit
        if r.Header.Get("Retry-After")!= "" || containsSecondaryRateLimitMessage(r) {
            retryAfter, err := parseRetryAfterHeader(r.Header.Get("Retry-After"))
            if err!= nil {
                // Use a default backoff duration of 1 minute
                retryAfter = 1 * time.Minute
            }
            return &AbuseRateLimitError{
                Response:   r,
                RetryAfter: retryAfter,
                Rate:       c.rate,
            }
        }
        return &PermissionError{err: "permission denied"}
    case http.StatusNotFound:
        return &NotFoundError{err: "not found"}
    case http.StatusUnprocessableEntity:
        return &ValidationError{err: "validation failed"}
    case http.StatusServiceUnavailable:
        return &ServerError{err: "service unavailable"}
    default:
        return &APIError{err: r.Status}
    }
}

func containsSecondaryRateLimitMessage(r *http.Response) bool {
    body, err := ioutil.ReadAll(r.Body)
    if err!= nil {
        return false
    }
    r.Body.Close()
    r.Body = ioutil.NopCloser(bytes.NewBuffer(body))

    return strings.Contains(string(body), "secondary rate limit") || strings.Contains(string(body), "abuse")
}

func parseRetryAfterHeader(header string) (time.Duration, error) {
    if i, err := strconv.Atoi(header); err == nil {
        return time.Duration(i) * time.Second, nil
    }
    if d, err := time.ParseDuration(header + "s"); err == nil {
        return d, nil
    }
    return 0, fmt.Errorf("invalid Retry-After header: %s", header)
}

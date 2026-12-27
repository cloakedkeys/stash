import React, { useState } from "react";
import { Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { faSignInAlt } from "@fortawesome/free-solid-svg-icons";
import { mutateImagesMerge } from "src/core/StashService";
import { objectTitle } from "src/core/files";
import { useToast } from "src/hooks/Toast";
import { FileSize } from "../Shared/FileSize";
import { ModalComponent } from "../Shared/Modal";
import { DuplicateImage, IImageMerge, mergedValues } from "./imageMerge";

const imageTitle = (image: DuplicateImage) =>
  objectTitle({ title: image.title, files: image.visual_files });

export const ImageFileInfo: React.FC<{ image: DuplicateImage }> = ({
  image,
}) => {
  const file = image.visual_files[0];
  if (!file) return null;
  return (
    <span className="text-muted">
      {file.width}×{file.height}, <FileSize size={file.size} />
    </span>
  );
};

interface IProps {
  merges: IImageMerge[];
  onClose: (merged: boolean) => void;
}

/** Merges images, after showing which of them stay. */
export const ImageMergeDialog: React.FC<IProps> = ({ merges, onClose }) => {
  const intl = useIntl();
  const Toast = useToast();
  const [deleteFiles, setDeleteFiles] = useState(false);
  const [addOCounts, setAddOCounts] = useState(true);
  const [done, setDone] = useState<number>();

  const removed = merges.reduce((n, m) => n + m.others.length, 0);

  async function onMerge() {
    let count = 0;
    try {
      // one after another, so that it's clear what was merged if one fails
      for (const merge of merges) {
        setDone(count);
        await mutateImagesMerge({
          source: merge.others.map((i) => i.id),
          destination: merge.keep.id,
          values: mergedValues(merge),
          o_counter: addOCounts,
          delete_source_files: deleteFiles,
          delete_generated: true,
        });
        count++;
      }
      Toast.success(
        intl.formatMessage({ id: "toast.merged_images" }, { count })
      );
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      Toast.error(
        merges.length === 1
          ? message
          : intl.formatMessage(
              { id: "toast.merged_images_failed" },
              { count, total: merges.length, message }
            )
      );
    } finally {
      setDone(undefined);
      onClose(count > 0);
    }
  }

  return (
    <ModalComponent
      show
      icon={faSignInAlt}
      header={intl.formatMessage({ id: "actions.merge" })}
      accept={{
        text: intl.formatMessage({ id: "actions.merge" }),
        variant: deleteFiles ? "danger" : "primary",
        onClick: onMerge,
      }}
      cancel={{ variant: "secondary", onClick: () => onClose(false) }}
      isRunning={done !== undefined}
    >
      <p>
        <FormattedMessage
          id="image_dupe_check.merge_summary"
          values={{ kept: merges.length, removed }}
        />
      </p>
      <ul className="image-merge-list list-unstyled">
        {merges.map(({ keep, others }) => (
          <li key={keep.id} className="mb-2">
            <img src={keep.paths.thumbnail ?? ""} alt="" height={60} />{" "}
            <strong>{imageTitle(keep)}</strong> <ImageFileInfo image={keep} />
            <div className="text-muted small text-break">
              {others.map(imageTitle).join(", ")}
            </div>
          </li>
        ))}
      </ul>
      <Form.Check
        id="image-merge-o-counts"
        label={intl.formatMessage({ id: "image_dupe_check.add_o_counts" })}
        checked={addOCounts}
        onChange={() => setAddOCounts(!addOCounts)}
      />
      <Form.Check
        id="image-merge-delete-files"
        label={intl.formatMessage({
          id: "image_dupe_check.delete_source_files",
        })}
        checked={deleteFiles}
        onChange={() => setDeleteFiles(!deleteFiles)}
      />
      <p className={deleteFiles ? "text-danger mt-2" : "text-muted mt-2"}>
        <FormattedMessage
          id={
            deleteFiles
              ? "image_dupe_check.files_deleted"
              : "image_dupe_check.files_move"
          }
        />
      </p>
      {done !== undefined && merges.length > 1 && (
        <p>
          <FormattedMessage
            id="image_dupe_check.merge_progress"
            values={{ done, total: merges.length }}
          />
        </p>
      )}
    </ModalComponent>
  );
};
